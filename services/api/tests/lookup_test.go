package tests

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type fakePages struct {
	mu    sync.Mutex
	calls []string
	page  func() ([]byte, error)
}

func (f *fakePages) Fetch(_ context.Context, address string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, address)
	return f.page()
}

func (f *fakePages) answer(p []byte, err error) { f.page = func() ([]byte, error) { return p, err } }

func sefazPage(t *testing.T, key string, number int) []byte {
	t.Helper()
	raw, err := os.ReadFile("../internal/modules/nfce/infrastructure/uf/testdata/amazonas.html")
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.NewReplacer("{{CHAVE}}", key, "{{NUMERO}}", strconv.Itoa(number)).Replace(string(raw)))
}

func (e *env) enableLookup() {
	e.exec(`UPDATE system_settings SET value = 'true' WHERE key = 'nfce.sefaz_lookup'`)
}

// lookups executa as consultas pendentes, ignorando a espera entre tentativas.
func (e *env) lookups(limit int) (n int) {
	e.Helper()
	for ; n < limit; n++ {
		e.exec(`UPDATE jobs SET run_at = now() WHERE kind = 'nfce.lookup' AND status = 'pending'`)
		worked, err := e.app.Lookups.RunOne(context.Background())
		if err != nil {
			e.Fatal(err)
		}
		if !worked {
			break
		}
	}
	return n
}

func (c *client) document(ws string, id any) response {
	c.Helper()
	return c.expect(200, "", c.do("GET", "/nfce/documents/"+id.(string), nil, "X-Workspace-Id", ws))
}

func TestLookupCompletesQRCode(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 7, "1")
	hash := strings.Repeat("A1", 20)

	// Desligada por padrão: nada sai da instalação.
	id := doc(c.expect(201, "", c.capture(ws, "qr_code", qrBase+k+"|2|1|1|"+hash)).body)["id"]
	if d := c.document(ws, id).body; d["lookup"] != nil || d["pageUrl"] != nil || e.lookups(9) != 0 {
		t.Errorf("consulta sem autorização: %v", d["lookup"])
	}
	c.expect(422, "LOOKUP_DISABLED", c.do("POST", "/nfce/documents/"+id.(string)+"/retry", nil, "X-Workspace-Id", ws))

	e.enableLookup()
	e.pages.answer(sefazPage(t, k, 7), nil)
	c.expect(200, "", c.do("PATCH", "/nfce/documents/"+id.(string), m{"version": 1, "totalAmount": "5.00", "reviewed": true}, "X-Workspace-Id", ws))
	// A chave sozinha não basta; ler o QR Code de uma nota já salva agenda a consulta uma vez.
	c.expect(200, "", c.capture(ws, "access_key", k))
	for range 3 {
		c.expect(200, "", c.capture(ws, "qr_code", qrBase+k+"|2|1|1|"+hash))
	}
	if d := c.document(ws, id).body; d["lookup"].(m)["status"] != "pending" || d["totalAmount"] != "5.00" {
		t.Errorf("%v", d)
	}
	if n := e.lookups(9); n != 1 || len(e.pages.calls) != 1 || e.pages.calls[0] != "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p="+k+"%7C2%7C1%7C1%7C"+hash {
		t.Errorf("%d tarefas, %v", n, e.pages.calls)
	}
	d := c.document(ws, id).body
	if d["dataSource"] != "sefaz" || d["processingStatus"] != "retrieved" || d["totalAmount"] != "1221.78" || d["issueDate"] != "2026-12-17" ||
		d["issuerName"] != "MERCADO FICTICIO & FILHOS LTDA" || len(d["items"].([]any)) != 2 || len(d["manualFields"].([]any)) != 0 || d["reviewedAt"] != nil ||
		d["fiscalStatus"] != "authorized" || d["fiscalStatusSource"] != "sefaz_page" || d["authorizedAt"] != nil || d["issuedAt"] != nil || d["lookup"].(m)["status"] != "done" {
		t.Errorf("%v", d)
	}
	if d["pageUrl"] != e.pages.calls[0] {
		t.Errorf("%v", d["pageUrl"])
	}
	h := c.expect(200, "", c.do("GET", "/nfce/documents/"+id.(string)+"/history", nil, "X-Workspace-Id", ws))
	if h.body["items"].([]any)[0].(m)["action"] != "document.lookup_completed" {
		t.Errorf("%v", h.body)
	}
	c.expect(422, "FIELD_NOT_EDITABLE", c.do("PATCH", "/nfce/documents/"+id.(string), m{"version": d["version"], "totalAmount": "1.00"}, "X-Workspace-Id", ws))
	// Nota completa não é consultada de novo.
	c.expect(200, "", c.capture(ws, "qr_code", qrBase+k+"|2|1|1|"+hash))
	if e.lookups(9) != 0 {
		t.Error("consultou outra vez")
	}

	// O XML prevalece e substitui os itens.
	if r := c.upload(ws, strings.Replace(nfceXML(k, 7, true), "12-24T", "12-17T", 1)).result(0); r["outcome"] != "completed" {
		t.Fatalf("%v", r)
	}
	d = c.document(ws, id).body
	if d["dataSource"] != "xml" || d["totalAmount"] != "3.33" || len(d["items"].([]any)) != 1 || d["fiscalStatusSource"] != "xml_protocol" || len(d["payments"].([]any)) != 1 {
		t.Errorf("%v", d)
	}
}

func TestLookupFailures(t *testing.T) {
	e := setup(t)
	e.enableLookup()
	c := e.register()
	ws, k := c.workspace(), key("13", 7, "1")
	e.pages.answer(nil, errors.New("fora do ar"))
	id := doc(c.expect(201, "", c.capture(ws, "qr_code", qrBase+k+"|3|1")).body)["id"]
	path := "/nfce/documents/" + id.(string) + "/retry"
	if n := e.lookups(20); n != 8 || len(e.pages.calls) != 8 {
		t.Errorf("%d tentativas", n)
	}
	d := c.document(ws, id).body
	if l := d["lookup"].(m); l["status"] != "failed" || l["error"] != "UNAVAILABLE" || d["dataSource"] != "qr_code" {
		t.Errorf("%v", d)
	}
	// Uma página de outra nota não é repetida nem gravada.
	e.pages.answer(sefazPage(t, key("13", 8, "1"), 8), nil)
	c.expect(200, "", c.do("POST", path, nil, "X-Workspace-Id", ws))
	if n := e.lookups(20); n != 1 {
		t.Errorf("%d tentativas", n)
	}
	if d = c.document(ws, id).body; d["lookup"].(m)["error"] != "MISMATCH" || d["totalAmount"] != nil {
		t.Errorf("%v", d)
	}
	// Se o XML chegar antes, a página não o substitui.
	e.pages.answer(sefazPage(t, k, 7), nil)
	c.expect(200, "", c.do("POST", path, nil, "X-Workspace-Id", ws))
	c.upload(ws, nfceXML(k, 7, true))
	e.lookups(20)
	if d = c.document(ws, id).body; d["dataSource"] != "xml" || d["totalAmount"] != "3.33" || d["lookup"].(m)["status"] != "done" {
		t.Errorf("%v", d)
	}
	// Ninguém de fora do workspace repete a consulta.
	if r := e.register().do("POST", path, nil, "X-Workspace-Id", ws); r.status == 200 {
		t.Errorf("%d", r.status)
	}
	// O pacote contábil aceita as notas vindas da página.
	k2 := key("13", 9, "1")
	e.pages.answer(sefazPage(t, k2, 9), nil)
	c.expect(201, "", c.capture(ws, "qr_code", qrBase+k2+"|3|1"))
	if e.lookups(20) != 1 || e.count(`SELECT count(*) FROM fiscal_documents WHERE data_source = 'sefaz'`) != 1 {
		t.Error("nota não completada")
	}
}

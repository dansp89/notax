package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"notax/api/internal/modules/nfce/infrastructure/sefaz"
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
	if d := c.document(ws, id).body; d["lookup"] != nil || d["pageUrl"] != "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p="+k || e.lookups(9) != 0 {
		t.Errorf("consulta sem autorização: %v", d["lookup"])
	}
	c.expect(422, "LOOKUP_DISABLED", c.do("POST", "/nfce/documents/"+id.(string)+"/retry", nil, "X-Workspace-Id", ws))

	e.enableLookup()
	e.pages.answer(sefazPage(t, k, 7), nil)
	c.expect(200, "", c.do("PATCH", "/nfce/documents/"+id.(string), m{"version": 1, "totalAmount": "5.00", "reviewed": true}, "X-Workspace-Id", ws))
	// Ler o QR Code de uma nota já salva agenda a consulta uma vez.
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

	// Sem a assinatura de quem emitiu, o arquivo não substitui a SEFAZ, mesmo que confira.
	forged := strings.Replace(nfceXML(k, 7, false), "Mercado Ficticio", "Outra Loja", 1)
	for _, x := range []string{forged, nfceXML(k, 7, true), strings.Replace(signed(t, nfceXML(k, 7, true)), "Arroz", "Notebook", 1)} {
		if r := c.upload(ws, x).result(0); errCode(r) != "XML_NOT_SIGNED" {
			t.Errorf("%v", r)
		}
	}
	// Um arquivo que desmente a SEFAZ no valor, na data ou no protocolo não muda nada.
	protocol := strings.ReplaceAll(d["authorizationProtocol"].(string), " ", "")
	same := strings.NewReplacer("12-24T", "12-17T", "<vNF>3.33", "<vNF>1221.78", "113260000000001", protocol).Replace(nfceXML(k, 7, true))
	for _, change := range [][2]string{{"<vNF>1221.78", "<vNF>3.33"}, {"<dhEmi>2026-12-17", "<dhEmi>2026-12-18"}, {"<nProt>" + protocol, "<nProt>999999999999999"}} {
		if r := c.upload(ws, signed(t, strings.Replace(same, change[0], change[1], 1))).result(0); errCode(r) != "XML_SEFAZ_MISMATCH" {
			t.Errorf("%s: %v", change[1], r)
		}
	}
	if now := c.document(ws, id).body; now["version"] != d["version"] || now["dataSource"] != "sefaz" {
		t.Errorf("%v", now)
	}
	// O que confere acrescenta os detalhes.
	if r := c.upload(ws, signed(t, same)).result(0); r["outcome"] != "completed" {
		t.Fatalf("%v", r)
	}
	d = c.document(ws, id).body
	if d["dataSource"] != "xml" || d["totalAmount"] != "1221.78" || len(d["items"].([]any)) != 1 || d["fiscalStatusSource"] != "xml_protocol" || d["signatureVerified"] != true || len(d["payments"].([]any)) != 1 {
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
	// Se o XML chegar antes e conferir, a página não o substitui.
	same := strings.NewReplacer("12-24T", "12-17T", "<vNF>3.33", "<vNF>1221.78")
	e.pages.answer(sefazPage(t, k, 7), nil)
	c.expect(200, "", c.do("POST", path, nil, "X-Workspace-Id", ws))
	c.upload(ws, signed(t, same.Replace(nfceXML(k, 7, true))))
	e.lookups(20)
	if d = c.document(ws, id).body; d["dataSource"] != "xml" || d["totalAmount"] != "1221.78" || d["lookup"].(m)["status"] != "done" {
		t.Errorf("%v", d)
	}
	// Se divergir, vale a página, e o protocolo do arquivo sai junto.
	k3 := key("13", 10, "1")
	e.pages.answer(sefazPage(t, k3, 10), nil)
	forged := doc(c.expect(201, "", c.capture(ws, "qr_code", qrBase+k3+"|3|1")).body)["id"]
	c.upload(ws, signed(t, strings.Replace(nfceXML(k3, 10, true), "113260000000001", "999999999999999", 1)))
	e.lookups(20)
	if d = c.document(ws, forged).body; d["dataSource"] != "sefaz" || d["totalAmount"] != "1221.78" || d["fiscalStatusSource"] != "sefaz_page" || d["authorizationProtocol"] == "999999999999999" {
		t.Errorf("%v", d)
	}
	c.expect(204, "", c.do("DELETE", "/nfce/documents/"+forged.(string), nil, "X-Workspace-Id", ws))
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

// A chave abre a mesma página do QR Code, sem o código da imagem.
func TestLookupByKey(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 7, "1")
	const page = "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p="
	// Uma nota guardada com a consulta desligada é completada depois.
	id := doc(c.expect(201, "", c.capture(ws, "access_key", k)).body)["id"]
	retry := func(id any) { c.expect(200, "", c.in(ws, "POST", "/nfce/documents/"+id.(string)+"/retry", nil)) }
	if e.lookups(9) != 0 {
		t.Error("consultou com a busca desligada")
	}
	e.enableLookup()
	e.pages.answer(sefazPage(t, k, 7), nil)
	retry(id)
	if n := e.lookups(9); n != 1 || e.pages.calls[0] != page+k {
		t.Errorf("%d tarefas, %v", n, e.pages.calls)
	}
	if d := c.document(ws, id).body; d["dataSource"] != "sefaz" || len(d["items"].([]any)) != 2 || d["totalAmount"] != "1221.78" || d["pageUrl"] != page+k {
		t.Errorf("%v", d)
	}

	// Com a busca ligada, basta capturar. Uma chave que não existe falha logo.
	k2 := key("13", 8, "1")
	e.pages.answer([]byte("<p>Nota não encontrada</p>"), nil)
	id = doc(c.expect(201, "", c.capture(ws, "access_key", k2)).body)["id"]
	if n := e.lookups(20); n != 3 {
		t.Errorf("%d tentativas", n)
	}
	if l := c.document(ws, id).body["lookup"].(m); l["status"] != "failed" || l["error"] != "UNEXPECTED_PAGE" {
		t.Errorf("%v", l)
	}
	// O QR Code lido depois vale mais, e a chave não o substitui.
	e.pages.answer(sefazPage(t, key("13", 9, "1"), 9), nil)
	c.expect(200, "", c.capture(ws, "qr_code", qrBase+k2+"|3|1"))
	e.lookups(9)
	e.pages.answer(sefazPage(t, k2, 8), nil)
	c.expect(200, "", c.capture(ws, "access_key", k2))
	if e.lookups(9); e.pages.calls[len(e.pages.calls)-1] != page+k2+"%7C3%7C1" {
		t.Errorf("%v", e.pages.calls)
	}
	if d := c.document(ws, id).body; d["dataSource"] != "sefaz" {
		t.Errorf("%v", d)
	}
}

func (f *fakePages) StartConsultation(context.Context, string) (sefaz.Challenge, error) {
	return sefaz.Challenge{SessionID: "s", Image: "data:image/jpeg;base64,eA==", MediaType: "image/jpeg"}, nil
}

func (f *fakePages) SubmitConsultation(context.Context, string, string, string) ([][]byte, error) {
	p, err := f.page()
	return [][]byte{[]byte("<html><iframe id='moldura'></iframe></html>"), p}, err
}

func TestConsultationByKeyIsSaved(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 7, "1")
	consult := func(key, captcha string) response {
		return c.in(ws, "POST", "/nfce/sefaz/consultations", m{"sessionId": "s", "accessKey": key, "captcha": captcha})
	}
	c.expect(422, "LOOKUP_DISABLED", consult(k, "AB12"))
	e.enableLookup()
	c.expect(200, "", c.in(ws, "POST", "/nfce/sefaz/consultations/challenge", nil))
	c.expect(400, "VALIDATION_FAILED", consult(k, "AB"))

	// Nada é gravado quando a SEFAZ recusa, falha ou mostra outra nota.
	e.pages.answer([]byte(`<div id="msgErro"> Código  incorreto. </div>`), nil)
	if r := c.expect(422, "SEFAZ_REFUSED", consult(k, "AB12")); !strings.Contains(r.body["error"].(m)["message"].(string), "Código incorreto.") {
		t.Error(r.body)
	}
	e.pages.answer([]byte("<p>manutenção</p>"), nil)
	c.expect(422, "SEFAZ_UNEXPECTED_PAGE", consult(k, "AB12"))
	e.pages.answer(sefazPage(t, key("13", 8, "1"), 8), nil)
	c.expect(422, "SEFAZ_MISMATCH", consult(k, "AB12"))
	e.pages.answer(nil, errors.New("fora do ar"))
	c.expect(422, "SEFAZ_UNAVAILABLE", consult(k, "AB12"))
	e.pages.answer(nil, sefaz.ErrSessionExpired)
	c.expect(422, "CAPTCHA_EXPIRED", consult(k, "AB12"))
	if n := len(c.expect(200, "", c.in(ws, "GET", "/nfce/documents", nil)).items()); n != 0 {
		t.Fatalf("%d notas gravadas", n)
	}

	e.pages.answer(sefazPage(t, k, 7), nil)
	id := doc(c.expect(201, "", consult(k, "AB12")).body)["id"]
	d := c.document(ws, id).body
	if d["dataSource"] != "sefaz" || d["fiscalStatus"] != "authorized" || d["totalAmount"] == nil || len(d["items"].([]any)) == 0 {
		t.Errorf("%v", d)
	}
	// O PDF traz o texto da página; a API não expõe o consumidor.
	pdf := func(id any) *httptest.ResponseRecorder { return c.download(ws, "/nfce/documents/"+id.(string)+"/pdf") }
	if r := pdf(id); r.Code != 200 || r.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.Body.Bytes(), []byte("%PDF")) || !strings.Contains(r.Header().Get("Content-Disposition"), "NFCe-7_") {
		t.Errorf("%d %v", r.Code, r.Header())
	}
	if r := c.download(ws, "/nfce/documents/"+id.(string)+"/pdf?layout=sefaz"); r.Code != 200 || !strings.Contains(r.Header().Get("Content-Disposition"), "_layout-SEFAZ.pdf") {
		t.Errorf("%d %v", r.Code, r.Header())
	}
	c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/nfce/documents/"+id.(string)+"/pdf?layout=x", nil))

	options := c.expect(200, "", c.in(ws, "GET", "/accounting/pdf-options", nil)).body
	if options["footer"] != true || options["side"] != true || len(options["sideFields"].([]any)) != 8 {
		t.Errorf("padrão: %v", options)
	}
	before := pdf(id).Body.Len()
	set := func(o m) response { return c.in(ws, "PUT", "/accounting/pdf-options", o) }
	c.expect(400, "VALIDATION_FAILED", set(m{"footer": true, "side": true, "sideFields": []string{}}))
	c.expect(400, "VALIDATION_FAILED", set(m{"footer": true, "side": true, "sideFields": []string{"x"}}))
	c.expect(400, "VALIDATION_FAILED", set(m{"footer": true, "footerText": strings.Repeat("a", 161)}))
	c.expect(200, "", set(m{"footer": false, "side": false, "sideFields": []string{"sheet", "note"}}))
	if o := c.expect(200, "", c.in(ws, "GET", "/accounting/pdf-options", nil)).body; o["footer"] != false || o["side"] != false || o["sideFields"].([]any)[0] != "note" {
		t.Errorf("%v", o)
	}
	if after := pdf(id).Body.Len(); after >= before {
		t.Errorf("o PDF não mudou: %d e %d bytes", before, after)
	}
	other := e.register()
	other.expect(404, "NOT_FOUND", other.in(ws, "GET", "/accounting/pdf-options", nil))
	if raw, _ := json.Marshal(d); strings.Contains(string(raw), "000.000.001-91") {
		t.Error("consumidor exposto na API")
	}
	stored := func() (n int) {
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM fiscal_documents WHERE receipt->'sections' IS NOT NULL`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Uma nota antiga, sem o texto, é completada por uma nova consulta.
	e.exec(`UPDATE fiscal_documents SET receipt = NULL`)
	defer func() {
		if n := stored(); n != 2 {
			t.Errorf("%d notas com o texto da página", n)
		}
	}()
	if r := c.expect(200, "", consult(k, "AB12")); r.str("outcome") != "duplicate" {
		t.Error(r.body)
	}

	// Uma nota só identificada passa a ter os itens.
	k2 := key("13", 9, "1")
	c.expect(201, "", c.capture(ws, "access_key", k2))
	e.pages.answer(sefazPage(t, k2, 9), nil)
	if r := c.expect(200, "", consult(k2, "AB12")); r.str("outcome") != "completed" || doc(r.body)["dataSource"] != "sefaz" {
		t.Error(r.body)
	}
}

package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"notax/api/internal/app"
	"notax/api/internal/core/identity"
)

// key monta uma chave sintética do Amazonas, ou de outra UF, com dígito válido.
func key(uf string, number int, emission string) string {
	k := fmt.Sprintf("%s2612112223330001816500100%07d%s12345678", uf, number, emission)
	sum, weight := 0, 2
	for i := len(k) - 1; i >= 0; i-- {
		sum += int(k[i]-'0') * weight
		if weight++; weight > 9 {
			weight = 2
		}
	}
	d := 11 - sum%11
	if d > 9 {
		d = 0
	}
	return fmt.Sprint(k, d)
}

func nfceXML(key string, number int, protocol bool) string {
	x := fmt.Sprintf(`<NFe xmlns="http://www.portalfiscal.inf.br/nfe"><infNFe versao="4.00" Id="NFe%s"><ide><cUF>%s</cUF><mod>65</mod><serie>1</serie><nNF>%d</nNF><dhEmi>2026-12-24T23:30:00-04:00</dhEmi><tpAmb>1</tpAmb></ide><emit><CNPJ>11222333000181</CNPJ><xNome>Mercado Ficticio</xNome><enderEmit><xMun>Manaus</xMun><UF>AM</UF></enderEmit></emit><det nItem="1"><prod><cProd>1</cProd><cEAN>SEM GTIN</cEAN><xProd>Arroz</xProd><uCom>KG</uCom><qCom>0.3330</qCom><vUnCom>10.0000000000</vUnCom><vProd>3.33</vProd><indTot>1</indTot></prod><imposto><ICMS><ICMS00><CST>00</CST><vBC>3.33</vBC><pICMS>20.00</pICMS><vICMS>0.67</vICMS></ICMS00></ICMS></imposto></det><total><ICMSTot><vProd>3.33</vProd><vNF>3.33</vNF></ICMSTot></total><pag><detPag><tPag>17</tPag><vPag>3.33</vPag></detPag></pag></infNFe><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><Reference><DigestValue>abc=</DigestValue></Reference></SignedInfo></Signature></NFe>`, key, key[:2], number)
	if !protocol {
		return x
	}
	return `<nfeProc xmlns="http://www.portalfiscal.inf.br/nfe">` + x + `<protNFe><infProt><tpAmb>1</tpAmb><chNFe>` + key +
		`</chNFe><dhRecbto>2026-12-24T23:30:05-04:00</dhRecbto><nProt>113260000000001</nProt><digVal>abc=</digVal><cStat>100</cStat></infProt></protNFe></nfeProc>`
}

const qrBase = "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p="

func (c *client) capture(ws, kind, value string, headers ...string) response {
	c.Helper()
	return c.do("POST", "/nfce/captures", m{"type": kind, "value": value}, append(headers, "X-Workspace-Id", ws)...)
}

func (c *client) upload(ws string, files ...string) response {
	c.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for i, f := range files {
		w, err := form.CreateFormFile("files", fmt.Sprintf("nota-%d.xml", i))
		if err != nil {
			c.Fatal(err)
		}
		w.Write([]byte(f))
	}
	form.Close()
	r := httptest.NewRequest("POST", app.Prefix+"/nfce/import/xml", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("X-Workspace-Id", ws)
	w := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(w, r)
	res := response{status: w.Code, header: w.Header()}
	if err := json.Unmarshal(w.Body.Bytes(), &res.body); err != nil {
		c.Fatalf("%s", w.Body)
	}
	return res
}

func (r response) result(i int) m { return r.body["results"].([]any)[i].(m) }

func doc(r m) m { return r["document"].(m) }

func errCode(r m) string {
	e, _ := r["error"].(m)
	s, _ := e["code"].(string)
	return s
}

func (e *env) storedFiles() (n int) {
	filepath.WalkDir(e.files, func(_ string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestCaptureByKeyAndQRCode(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	k := key("13", 1, "9")
	r := c.expect(201, "", c.capture(ws, "access_key", k))
	d := doc(r.body)
	if d["processingStatus"] != "identified" || d["fiscalStatus"] != "unknown" || d["totalAmount"] != nil || d["issueDate"] != nil || d["competence"] != "2026-12" {
		t.Errorf("dados não informados devem ficar vazios: %v", d)
	}
	// O QR Code de contingência acrescenta data e valor ao mesmo documento.
	r = c.expect(200, "", c.capture(ws, "qr_code", qrBase+k+"|3|1|24|10.50|||assinatura"))
	if up := doc(r.body); r.str("outcome") != "completed" || up["id"] != d["id"] || up["totalAmount"] != "10.50" || up["issueDate"] != "2026-12-24" {
		t.Errorf("%v", r.body)
	}
	if r = c.expect(200, "", c.capture(ws, "access_key", k)); r.str("outcome") != "duplicate" || doc(r.body)["totalAmount"] != "10.50" {
		t.Errorf("a chave não pode apagar dados: %v", r.body)
	}
	if n := e.count(`SELECT count(*) FROM fiscal_captures`); n != 3 {
		t.Errorf("%d tentativas registradas", n)
	}

	c.expect(422, "UF_NOT_SUPPORTED", c.capture(ws, "access_key", key("35", 1, "1")))
	c.expect(422, "INVALID_ACCESS_KEY", c.capture(ws, "access_key", k[:43]+"X"))
	c.expect(422, "QR_CODE_HOST_NOT_ALLOWED", c.capture(ws, "qr_code", "https://169.254.169.254/?p="+key("13", 2, "1")+"|3|1"))
	c.expect(422, "QR_CODE_HOST_NOT_ALLOWED", c.capture(ws, "qr_code", "https://sistemas.sefaz.am.gov.br.mal.test/?p="+key("13", 2, "1")+"|3|1"))
	c.expect(400, "VALIDATION_FAILED", c.capture(ws, "foto", "x"))
	c.expect(400, "WORKSPACE_REQUIRED", c.do("GET", "/nfce/documents", nil))
}

func TestSimultaneousCapture(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 1, "1")
	outcomes := make([]string, 12)
	var wg sync.WaitGroup
	for i := range outcomes {
		wg.Go(func() {
			if i%2 == 0 {
				outcomes[i] = c.capture(ws, "access_key", k).str("outcome")
			} else {
				outcomes[i], _ = c.upload(ws, nfceXML(k, 1, true)).result(0)["outcome"].(string)
			}
		})
	}
	wg.Wait()
	created := 0
	for _, o := range outcomes {
		if o == "created" {
			created++
		} else if o != "duplicate" && o != "completed" {
			t.Errorf("resultado %q", o)
		}
	}
	if created != 1 || e.count(`SELECT count(*) FROM fiscal_documents`) != 1 || e.count(`SELECT count(*) FROM fiscal_document_items`) != 1 || e.storedFiles() != 1 {
		t.Errorf("criados: %d %v, arquivos: %d", created, outcomes, e.storedFiles())
	}
}

func TestIdempotencyKey(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 1, "1")
	id := identity.New().String()
	var wg sync.WaitGroup
	statuses := make([]int, 6)
	for i := range statuses {
		wg.Go(func() { statuses[i] = c.capture(ws, "access_key", k, "Idempotency-Key", id).status })
	}
	wg.Wait()
	if slices.Min(statuses) != 201 || slices.Max(statuses) != 201 {
		t.Errorf("a repetição deve devolver o resultado original: %v", statuses)
	}
	if n := e.count(`SELECT count(*) FROM fiscal_captures`); n != 1 {
		t.Errorf("%d capturas", n)
	}
	c.expect(409, "IDEMPOTENCY_KEY_REUSED", c.capture(ws, "access_key", key("13", 2, "1"), "Idempotency-Key", id))
	c.expect(400, "INVALID_IDEMPOTENCY_KEY", c.capture(ws, "access_key", k, "Idempotency-Key", "a b"))
	// Uma tentativa recusada não consome a chave.
	other := identity.New().String()
	c.expect(422, "INVALID_ACCESS_KEY", c.capture(ws, "access_key", "123", "Idempotency-Key", other))
	c.expect(201, "", c.capture(ws, "access_key", key("13", 3, "1"), "Idempotency-Key", other))
}

func TestOfflineBatch(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	item := func(value string) m { return m{"id": identity.New(), "type": "access_key", "value": value} }
	batch := m{"items": []m{item(key("13", 1, "1")), item("123"), item(key("35", 1, "1")), item(key("13", 1, "1")), item(key("13", 2, "1"))}}
	for range 2 { // a segunda sincronização repete tudo
		r := c.expect(200, "", c.do("POST", "/nfce/captures/batch", batch, "X-Workspace-Id", ws))
		got := []any{r.result(0)["outcome"], errCode(r.result(1)), errCode(r.result(2)), r.result(3)["outcome"], r.result(4)["outcome"]}
		if want := []any{"created", "INVALID_ACCESS_KEY", "UF_NOT_SUPPORTED", "duplicate", "created"}; !slices.Equal(got, want) {
			t.Errorf("%v", got)
		}
	}
	if n := e.count(`SELECT count(*) FROM fiscal_captures`); n != 3 {
		t.Errorf("%d capturas", n)
	}
	c.expect(400, "VALIDATION_FAILED", c.do("POST", "/nfce/captures/batch", m{"items": []m{{"id": "1", "type": "access_key", "value": "x"}}}, "X-Workspace-Id", ws))
}

func TestImportXML(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k1, k2 := c.workspace(), key("13", 1, "1"), key("13", 2, "1")
	c.expect(201, "", c.capture(ws, "access_key", k1))

	r := c.expect(200, "", c.upload(ws, nfceXML(k1, 1, false), nfceXML(k2, 2, true), "lixo", nfceXML(key("35", 1, "1"), 1, true), nfceXML(k2, 2, true)))
	if r.result(0)["outcome"] != "completed" || r.result(1)["outcome"] != "created" || errCode(r.result(2)) != "INVALID_XML" ||
		errCode(r.result(3)) != "UF_NOT_SUPPORTED" || r.result(4)["outcome"] != "duplicate" {
		t.Fatalf("%v", r.body)
	}
	if doc(r.result(0))["fiscalStatus"] != "unknown" || doc(r.result(1))["fiscalStatus"] != "authorized" || doc(r.result(1))["fiscalStatusSource"] != "xml_protocol" {
		t.Error("a situação só pode vir do protocolo")
	}
	if e.storedFiles() != 2 {
		t.Errorf("%d arquivos", e.storedFiles())
	}
	// O XML com protocolo completa a nota importada sem ele.
	r = c.upload(ws, nfceXML(k1, 1, true))
	if r.result(0)["outcome"] != "completed" || doc(r.result(0))["fiscalStatus"] != "authorized" {
		t.Errorf("%v", r.body)
	}

	d := c.expect(200, "", c.do("GET", "/nfce/documents/"+doc(r.result(0))["id"].(string), nil, "X-Workspace-Id", ws)).body
	it := d["items"].([]any)[0].(m)
	tax := it["taxes"].([]any)[0].(m)
	if d["issueDate"] != "2026-12-24" || d["totalAmount"] != "3.33" || it["quantity"] != "0.3330" || it["unitPrice"] != "10.0000000000" ||
		tax["amount"] != "0.67" || tax["rate"] != "20.0000" || len(d["items"].([]any)) != 1 || d["payments"].([]any)[0].(m)["methodCode"] != "17" {
		t.Errorf("%v", d)
	}
	if !strings.HasPrefix(d["lookupUrl"].(string), "https://sistemas.sefaz.am.gov.br/") {
		t.Errorf("%v", d["lookupUrl"])
	}
	big := c.upload(ws, strings.Repeat("x", 2<<20+1), nfceXML(key("13", 3, "1"), 3, true))
	if errCode(big.result(0)) != "FILE_TOO_LARGE" || big.result(1)["outcome"] != "created" {
		t.Errorf("%v", big.body)
	}
	c.expect(400, "VALIDATION_FAILED", c.upload(ws))
	c.expect(400, "UPLOAD_TOO_LARGE", c.upload(ws, strings.Repeat("x", 26<<20)))
}

func TestStorageFailureLeavesNothing(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	if err := os.WriteFile(filepath.Join(e.files, ws), nil, 0o600); err != nil { // impede criar o diretório
		t.Fatal(err)
	}
	c.expect(500, "INTERNAL_ERROR", c.upload(ws, nfceXML(key("13", 1, "1"), 1, true)))
	if n := e.count(`SELECT count(*) FROM fiscal_documents`); n != 0 {
		t.Error("documento gravado sem o arquivo original")
	}
}

func TestDocumentIsolationAndList(t *testing.T) {
	e := setup(t)
	a, b, viewer := e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": viewer.email, "role": "viewer"}))
	k := key("13", 1, "1")
	id := doc(a.expect(201, "", a.capture(ws, "access_key", k)).body)["id"].(string)
	a.expect(201, "", a.capture(ws, "access_key", key("13", 2, "1")))

	b.expect(404, "NOT_FOUND", b.capture(ws, "access_key", k))
	b.expect(404, "NOT_FOUND", b.upload(ws, nfceXML(k, 1, true)))
	b.expect(404, "NOT_FOUND", b.do("GET", "/nfce/documents", nil, "X-Workspace-Id", ws))
	b.expect(404, "NOT_FOUND", b.do("GET", "/nfce/documents/"+id, nil, "X-Workspace-Id", ws))
	b.expect(404, "NOT_FOUND", b.do("GET", "/nfce/documents/"+id, nil, "X-Workspace-Id", b.workspace()))
	// A mesma nota em outro workspace é um documento independente.
	if other := b.expect(201, "", b.capture(b.workspace(), "access_key", k)); doc(other.body)["id"] == id {
		t.Error("documento compartilhado entre workspaces")
	}
	viewer.expect(200, "", viewer.do("GET", "/nfce/documents/"+id, nil, "X-Workspace-Id", ws))
	viewer.expect(403, "FORBIDDEN", viewer.do("DELETE", "/nfce/documents/"+id, nil, "X-Workspace-Id", ws))
	viewer.expect(403, "FORBIDDEN", viewer.capture(ws, "access_key", k))

	page := a.expect(200, "", a.do("GET", "/nfce/documents?limit=1&competence=2026-12", nil, "X-Workspace-Id", ws))
	next := a.expect(200, "", a.do("GET", "/nfce/documents?limit=1&cursor="+page.str("nextCursor"), nil, "X-Workspace-Id", ws))
	if next.body["items"].([]any)[0].(m)["id"] != id || next.body["nextCursor"] != nil {
		t.Errorf("%v", next.body)
	}
	if empty := a.do("GET", "/nfce/documents?competence=2026-11", nil, "X-Workspace-Id", ws); len(empty.body["items"].([]any)) != 0 {
		t.Errorf("%v", empty.body)
	}
	a.expect(400, "VALIDATION_FAILED", a.do("GET", "/nfce/documents?competence=2026-13", nil, "X-Workspace-Id", ws))
}

func TestDisabledModule(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO module_settings (id, module, workspace_id, enabled) VALUES ($1, 'nfce', $2, false)`, identity.New(), ws); err != nil {
		t.Fatal(err)
	}
	c.expect(403, "MODULE_DISABLED", c.capture(ws, "access_key", key("13", 1, "1")))
}

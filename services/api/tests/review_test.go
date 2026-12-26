package tests

import (
	"io/fs"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"notax/api/internal/app"
)

func (c *client) in(ws, method, path string, body any) response {
	c.Helper()
	return c.do(method, path, body, "X-Workspace-Id", ws)
}

func (r response) items() []any { l, _ := r.body["items"].([]any); return l }

func TestReviewManualData(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 1, "1")
	path := "/nfce/documents/" + doc(c.capture(ws, "access_key", k).body)["id"].(string)
	patch := func(status int, code string, body m) response {
		t.Helper()
		return c.expect(status, code, c.in(ws, "PATCH", path, body))
	}
	patch(400, "VALIDATION_FAILED", m{"version": 1, "issueDate": "2026-11-30"}) // fora do mês da chave
	patch(400, "VALIDATION_FAILED", m{"version": 1, "totalAmount": "10,50"})
	patch(400, "VALIDATION_FAILED", m{"version": 1, "issuerName": "a\nb"})
	patch(400, "VALIDATION_FAILED", m{"version": 1, "notes": strings.Repeat("x", 1001)})

	r := patch(200, "", m{"version": 1, "issueDate": "2026-12-24", "totalAmount": "010.5", "issuerName": "Padaria", "notes": "Café\nda manhã", "reviewed": true})
	if r.body["totalAmount"] != "10.50" || r.body["issuerName"] != "Padaria" || r.body["processingStatus"] != "reviewed" || r.body["reviewedByName"] != "Pessoa Teste" ||
		len(r.body["manualFields"].([]any)) != 3 || r.body["version"] != 2.0 {
		t.Errorf("%v", r.body)
	}
	patch(409, "VERSION_CONFLICT", m{"version": 1, "notes": "x"})
	// Repetir os mesmos valores não cria versão nem histórico.
	if r = patch(200, "", m{"version": 2, "totalAmount": "10.50", "reviewed": true}); r.body["version"] != 2.0 {
		t.Errorf("versão %v", r.body["version"])
	}
	if r = patch(200, "", m{"version": 2, "totalAmount": "11"}); r.body["processingStatus"] != "identified" || r.body["reviewedAt"] != nil {
		t.Error("mudar dados deve desfazer a revisão")
	}
	if r = patch(200, "", m{"version": 3, "issuerName": "", "notes": ""}); r.body["issuerName"] != nil || r.body["notes"] != nil || len(r.body["manualFields"].([]any)) != 2 {
		t.Errorf("%v", r.body)
	}
	r = patch(200, "", m{"version": 4, "issuerName": "Padaria", "reviewed": true})

	// O XML substitui o que foi digitado e pede nova revisão.
	c.expect(200, "", c.upload(ws, nfceXML(k, 1, true)))
	r = c.expect(200, "", c.in(ws, "GET", path, nil))
	if r.body["issuerName"] != "Mercado Ficticio" || r.body["totalAmount"] != "3.33" || len(r.body["manualFields"].([]any)) != 0 || r.body["processingStatus"] != "retrieved" {
		t.Errorf("%v", r.body)
	}
	v := r.body["version"]
	patch(422, "FIELD_NOT_EDITABLE", m{"version": v, "totalAmount": "1.00"})
	patch(422, "FIELD_NOT_EDITABLE", m{"version": v, "issuerName": ""})
	patch(200, "", m{"version": v, "reviewed": true})

	h := c.expect(200, "", c.in(ws, "GET", path+"/history", nil)).items()
	if len(h) != 7 { // 2 capturas e 5 alterações
		t.Fatalf("%d registros: %v", len(h), h)
	}
	if last := h[6].(m); last["action"] != "capture.created" || last["actorName"] != "Pessoa Teste" {
		t.Errorf("%v", last)
	}
	if replaced := h[1].(m)["details"].(m)["replacedManualFields"].([]any); len(replaced) != 3 {
		t.Errorf("%v", h[1])
	}
	change := h[4].(m)["details"].(m)["changes"].(m)["totalAmount"].(m)
	if change["from"] != "10.50" || change["to"] != "11" && change["to"] != "11.00" {
		t.Errorf("%v", change)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE metadata::text LIKE '%Café%'`); n != 0 {
		t.Error("observação copiada para a auditoria")
	}
	page := c.expect(200, "", c.in(ws, "GET", path+"/history?limit=3", nil))
	if next := c.in(ws, "GET", path+"/history?limit=10&cursor="+page.str("nextCursor"), nil).items(); len(next) != 4 {
		t.Errorf("%d na segunda página", len(next))
	}
}

func TestQRCodeReplacesManualData(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 1, "9")
	path := "/nfce/documents/" + doc(c.capture(ws, "access_key", k).body)["id"].(string)
	c.expect(200, "", c.in(ws, "PATCH", path, m{"version": 1, "totalAmount": "9.00", "issuerName": "Feira", "reviewed": true}))
	r := c.expect(200, "", c.capture(ws, "qr_code", qrBase+k+"|3|1|24|10.50|||x"))
	d := doc(r.body)
	if manual := d["manualFields"].([]any); d["totalAmount"] != "10.50" || len(manual) != 1 || manual[0] != "issuerName" || d["processingStatus"] != "identified" {
		t.Errorf("%v", d)
	}
	c.expect(422, "FIELD_NOT_EDITABLE", c.in(ws, "PATCH", path, m{"version": 3, "totalAmount": "9.00"}))
}

func TestSimultaneousReview(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	path := "/nfce/documents/" + doc(c.capture(ws, "access_key", key("13", 1, "1")).body)["id"].(string)
	statuses := make([]int, 6)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = c.in(ws, "PATCH", path, m{"version": 1, "notes": strings.Repeat("x", i+1)}).status
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != 200 || statuses[1] != 409 {
		t.Errorf("só uma edição pode vencer: %v", statuses)
	}
}

func TestFilters(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, strings.NewReplacer("Mercado Ficticio", "Açaí do Zé", "Arroz", "Feijão 100%").Replace(nfceXML(key("13", 41, "1"), 41, true)))
	id := doc(c.capture(ws, "access_key", key("13", 42, "1")).body)["id"].(string)
	c.expect(200, "", c.in(ws, "PATCH", "/nfce/documents/"+id, m{"version": 1, "reviewed": true}))
	for query, want := range map[string]int{
		"": 2, "q=acai": 1, "q=FEIJAO": 1, "q=100%25": 1, "q=_": 0, "q=41": 1, "q=42": 1, "q=12": 0,
		"q=" + url.QueryEscape("11.222.333/0001-81"): 2, "q=" + key("13", 42, "1"): 1, "q=nada": 0,
		"status=reviewed": 1, "status=retrieved": 1, "status=identified": 0, "status=reviewed&q=acai": 0, "competence=2026-12&q=acai": 1,
	} {
		if got := len(c.expect(200, "", c.in(ws, "GET", "/nfce/documents?"+query, nil)).items()); got != want {
			t.Errorf("%s: %d, esperado %d", query, got, want)
		}
	}
	c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/nfce/documents?status=x", nil))
	c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/nfce/documents?q=%00", nil))
	c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/nfce/documents?q=%ff", nil))
}

func (c *client) download(ws, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", app.Prefix+path, nil)
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("X-Workspace-Id", ws)
	w := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(w, r)
	return w
}

func TestFilesAndAudit(t *testing.T) {
	e := setup(t)
	a, b, viewer := e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": viewer.email, "role": "viewer"}))
	xml := nfceXML(key("13", 1, "1"), 1, true)
	path := "/nfce/documents/" + doc(a.upload(ws, xml).result(0))["id"].(string)
	other := "/nfce/documents/" + doc(a.capture(ws, "access_key", key("13", 2, "1")).body)["id"].(string)

	files := viewer.expect(200, "", viewer.in(ws, "GET", path+"/files", nil)).items()
	file := files[0].(m)
	if len(files) != 1 || file["name"] != "nota-0.xml" || file["size"] != float64(len(xml)) {
		t.Fatalf("%v", files)
	}
	filePath := "/files/" + file["id"].(string)
	w := viewer.download(ws, path+filePath)
	if w.Code != 200 || w.Body.String() != xml || w.Header().Get("Content-Disposition") != "attachment; filename=nota-0.xml" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	for _, p := range []string{path, path + "/files", path + "/history", path + filePath} {
		b.expect(404, "NOT_FOUND", b.in(ws, "GET", p, nil))
		b.expect(404, "NOT_FOUND", b.in(b.workspace(), "GET", p, nil))
	}
	b.expect(404, "NOT_FOUND", b.in(ws, "PATCH", path, m{"version": 1, "reviewed": true}))
	b.expect(404, "NOT_FOUND", b.in(b.workspace(), "PATCH", path, m{"version": 1, "reviewed": true}))
	b.expect(404, "NOT_FOUND", b.in(ws, "GET", "/audit-logs", nil))
	a.expect(404, "NOT_FOUND", a.in(ws, "GET", other+filePath, nil)) // arquivo de outra nota
	viewer.expect(403, "FORBIDDEN", viewer.in(ws, "PATCH", path, m{"version": 1, "reviewed": true}))
	viewer.expect(403, "FORBIDDEN", viewer.in(ws, "GET", "/audit-logs", nil))

	logs := a.expect(200, "", a.in(ws, "GET", "/audit-logs", nil)).items()
	if first := logs[0].(m); first["action"] != "document.file_downloaded" || first["actorName"] != "Pessoa Teste" {
		t.Errorf("%v", first)
	}
	if n := len(b.expect(200, "", b.in(b.workspace(), "GET", "/audit-logs", nil)).items()); n != 1 {
		t.Errorf("%d registros no outro workspace", n)
	}

	// Um arquivo adulterado no storage não é entregue.
	filepath.WalkDir(e.files, func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			return os.WriteFile(p, []byte("adulterado"), 0o600)
		}
		return nil
	})
	a.expect(500, "INTERNAL_ERROR", a.in(ws, "GET", path+filePath, nil))
}

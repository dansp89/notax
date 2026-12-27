package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// period devolve a única competência do workspace.
func (c *client) period(ws string) m {
	c.Helper()
	items := c.expect(200, "", c.in(ws, "GET", "/fiscal-periods", nil)).items()
	if len(items) != 1 {
		c.Fatalf("%d competências", len(items))
	}
	return items[0].(m)
}

func (c *client) periodPath(ws string) string {
	return "/fiscal-periods/" + c.period(ws)["id"].(string)
}

func (c *client) review(ws, path string) m {
	c.Helper()
	return c.expect(200, "", c.in(ws, "GET", path+"/summary", nil)).body
}

func (c *client) closePeriod(ws, path string) response {
	c.Helper()
	r := c.in(ws, "POST", path+"/close", m{"revision": c.review(ws, path)["revision"], "acknowledgePending": true})
	if r.status != 202 {
		return r
	}
	if r.str("status") != "closing" {
		c.Fatalf("%v", r.body)
	}
	c.runClosings()
	return c.in(ws, "GET", path, nil)
}

func (e *env) runClosings() {
	e.Helper()
	for {
		worked, err := e.app.Closings.RunOne(context.Background())
		if err != nil {
			e.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func (c *client) packages(ws string) []any {
	c.Helper()
	return c.expect(200, "", c.in(ws, "GET", "/accounting/packages", nil)).items()
}

// unzip baixa o pacote e confere tamanho e hash de cada arquivo com o manifesto.
func (c *client) unzip(ws string, pkg m) (map[string][]byte, m) {
	c.Helper()
	w := c.download(ws, "/accounting/packages/"+pkg["id"].(string)+"/download")
	data := w.Body.Bytes()
	if sum := sha256.Sum256(data); w.Code != 200 || hex.EncodeToString(sum[:]) != pkg["sha256"] || float64(len(data)) != pkg["size"] ||
		w.Header().Get("Content-Type") != "application/zip" || w.Header().Get("Content-Disposition") != "attachment; filename="+pkg["fileName"].(string) || !packageNamePattern.MatchString(pkg["fileName"].(string)) {
		c.Fatalf("download: %d %v", w.Code, w.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		c.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			c.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			c.Fatal(err)
		}
		root, name, _ := strings.Cut(f.Name, "/")
		if _, repeated := files[name]; repeated || !strings.HasPrefix(pkg["fileName"].(string), root+"_") {
			c.Fatalf("arquivo repetido ou fora da pasta: %s", f.Name)
		}
		files[name] = b
	}
	var manifest m
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		c.Fatal(err)
	}
	listed := manifest["files"].([]any)
	if len(listed) != len(files)-1 {
		c.Errorf("manifesto lista %d de %d arquivos", len(listed), len(files)-1)
	}
	for _, x := range listed {
		f := x.(m)
		b := files[f["path"].(string)]
		if sum := sha256.Sum256(b); f["sha256"] != hex.EncodeToString(sum[:]) || f["size"] != float64(len(b)) {
			c.Errorf("manifesto divergente: %v", f)
		}
	}
	return files, manifest
}

var packageNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]+_2026-12_\d{4}-\d\d-\d\d_\d\dh\d\dm\d\d\.zip$`)

func (e *env) csv(files map[string][]byte, name string) [][]string {
	e.Helper()
	b, bom := bytes.CutPrefix(files["02_Planilhas/"+name], []byte("\ufeff"))
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil || !bom || len(rows) == 0 {
		e.Fatalf("%s: bom %v, %d linhas, %v", name, bom, len(rows), err)
	}
	return rows[1:]
}

func TestPeriodSummary(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true), nfceXML(key("13", 2, "1"), 2, false))
	c.capture(ws, "access_key", key("13", 3, "1"))
	manual := doc(c.capture(ws, "access_key", key("13", 4, "1")).body)["id"].(string)
	c.expect(200, "", c.in(ws, "PATCH", "/nfce/documents/"+manual, m{"version": 1, "totalAmount": "0.01", "issuerName": "Zé digitado", "issueDate": "2026-12-01", "reviewed": true}))

	p := c.period(ws)
	if p["competence"] != "2026-12" || p["status"] != "open" || p["documentCount"] != 4.0 || p["totalAmount"] != "6.67" || p["changedAfterClosing"] != 0.0 || p["closedAt"] != nil {
		t.Errorf("%v", p)
	}
	s := c.review(ws, "/fiscal-periods/"+p["id"].(string))
	for k, want := range map[string]any{"documentCount": 4.0, "completeCount": 2.0, "reviewedCount": 1.0, "withoutTotalCount": 1.0, "itemCount": 2.0, "totalAmount": "6.67", "pendingDocumentCount": 3.0} {
		if s[k] != want {
			t.Errorf("%s = %v, esperado %v", k, s[k], want)
		}
	}
	pending := map[string]any{}
	for _, x := range s["pending"].([]any) {
		pending[x.(m)["code"].(string)] = x.(m)["documentCount"]
	}
	if fmt.Sprint(pending) != "map[FISCAL_STATUS_UNKNOWN:1 MANUAL_DATA:1 MISSING_DATA:2 MISSING_ISSUE_DATE:1 MISSING_TOTAL:1]" {
		t.Error(pending)
	}
	if fmt.Sprint(s["taxes"]) != "[map[amount:1.34 tax:ICMS]]" {
		t.Error(s["taxes"])
	}
	if i := s["issuers"].([]any); len(i) != 1 || i[0].(m)["name"] != "Mercado Ficticio" || i[0].(m)["totalAmount"] != "6.67" || i[0].(m)["documentCount"] != 4.0 {
		t.Error(i)
	}
}

func TestOpenPeriod(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	for _, bad := range []string{"", "2026-13", "2026-1", "9999-01", "1999-12", "2026-12-01"} {
		c.expect(400, "VALIDATION_FAILED", c.in(ws, "POST", "/fiscal-periods", m{"competence": bad}))
	}
	a := c.expect(200, "", c.in(ws, "POST", "/fiscal-periods", m{"competence": "2026-03"}))
	b := c.expect(200, "", c.in(ws, "POST", "/fiscal-periods", m{"competence": "2026-03"}))
	if a.str("id") != b.str("id") {
		t.Error("competência duplicada")
	}
	path := "/fiscal-periods/" + a.str("id")
	s := c.review(ws, path)
	if s["totalAmount"] != "0.00" || len(s["issuers"].([]any)) != 0 || len(s["taxes"].([]any)) != 0 || len(s["pending"].([]any)) != 0 {
		t.Errorf("%v", s)
	}
	c.expect(422, "PERIOD_EMPTY", c.closePeriod(ws, path))
	for _, x := range []string{"2026-01", "2026-05", "2025-12"} {
		c.expect(200, "", c.in(ws, "POST", "/fiscal-periods", m{"competence": x}))
	}
	got, cursor := []string{}, ""
	for {
		r := c.expect(200, "", c.in(ws, "GET", "/fiscal-periods?limit=2&cursor="+cursor, nil))
		for _, x := range r.items() {
			got = append(got, x.(m)["competence"].(string))
		}
		if cursor = r.str("nextCursor"); cursor == "" {
			break
		}
	}
	if !slices.Equal(got, []string{"2026-05", "2026-03", "2026-01", "2025-12"}) {
		t.Error(got)
	}
}

func TestCloseReopenAndVersions(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws, k := c.workspace(), key("13", 1, "1")
	xml := strings.Replace(nfceXML(k, 1, true), "Arroz", `=HYPERLINK("http://mal.test";"x")`, 1)
	c.upload(ws, xml)
	manual := "/nfce/documents/" + doc(c.capture(ws, "access_key", key("13", 2, "1")).body)["id"].(string)
	c.expect(200, "", c.in(ws, "PATCH", manual, m{"version": 1, "totalAmount": "1234.50", "notes": "segredo", "reviewed": true}))
	path := c.periodPath(ws)

	rev := c.review(ws, path)["revision"]
	c.expect(422, "PENDING_DOCUMENTS", c.in(ws, "POST", path+"/close", m{"revision": rev}))
	c.expect(200, "", c.in(ws, "PATCH", manual, m{"version": 2, "notes": "final"}))
	c.expect(409, "PERIOD_CHANGED", c.in(ws, "POST", path+"/close", m{"revision": rev, "acknowledgePending": true}))
	c.expect(409, "PERIOD_CHANGED", c.in(ws, "POST", path+"/close", m{"acknowledgePending": true}))
	if e.storedFiles() != 1 || len(c.packages(ws)) != 0 {
		t.Fatal("fechamento recusado deixou rastros")
	}

	r := c.expect(200, "", c.closePeriod(ws, path))
	if r.str("status") != "closed" || r.str("closedByName") != "Pessoa Teste" || r.body["changedAfterClosing"] != 0.0 {
		t.Errorf("%v", r.body)
	}
	c.expect(409, "PERIOD_CLOSED", c.closePeriod(ws, path))
	first := c.packages(ws)[0].(m)
	files, manifest := c.unzip(ws, first)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	want := []string{"00_Resumo_2026-12.pdf", "01_Notas_Fiscais/2026-12-24_NFCe-1_Mercado-Ficticio_BRL-3,33.pdf", "01_Notas_Fiscais/2026-12-sem-data_NFCe-2_Emitente-11222333000181_BRL-1.234,50_incompleta.pdf",
		"01_Notas_Fiscais/Layout_SEFAZ/2026-12-24_NFCe-1_Mercado-Ficticio_BRL-3,33.pdf",
		"02_Planilhas/compras.csv", "02_Planilhas/documentos.csv", "02_Planilhas/historico.csv", "02_Planilhas/itens.csv", "02_Planilhas/pendencias.csv", "02_Planilhas/tributos.csv", "manifest.json"}
	if !slices.Equal(names, want) {
		t.Errorf("%v", names)
	}
	if !bytes.HasPrefix(files["00_Resumo_2026-12.pdf"], []byte("%PDF-")) {
		t.Error("PDF inválido")
	}
	if manifest["version"] != 1.0 || manifest["packageId"] != first["id"] || manifest["summary"].(m)["totalAmount"] != "1237.83" {
		t.Errorf("%v", manifest)
	}
	docs := e.csv(files, "documentos.csv")
	if len(docs) != 2 || docs[0][0] != "24/12/2026" || strings.ReplaceAll(docs[0][1], " ", "") != k || docs[0][4] != "11.222.333/0001-81" || docs[0][6] != "3,33" || docs[1][6] != "1234,50" || docs[1][14] != "final" {
		t.Errorf("%q", docs)
	}
	items := e.csv(files, "itens.csv")
	if len(items) != 1 || items[0][4] != `'=HYPERLINK("http://mal.test";"x")` || items[0][9] != "0,3330" {
		t.Errorf("%q", items)
	}
	if taxes := e.csv(files, "tributos.csv"); len(taxes) != 1 || taxes[0][2] != "ICMS" || taxes[0][6] != "0,67" {
		t.Errorf("%q", taxes)
	}
	if p := e.csv(files, "compras.csv"); len(p) != 1 || p[0][2] != "2" || p[0][3] != "1237,83" {
		t.Errorf("%q", p)
	}
	if len(e.csv(files, "pendencias.csv")) != 3 { // sem os dados, sem data, dado manual
		t.Errorf("%s", files["02_Planilhas/pendencias.csv"])
	}
	if h := e.csv(files, "historico.csv"); len(h) < 3 || bytes.Contains(files["02_Planilhas/historico.csv"], []byte("segredo")) {
		t.Errorf("%q", h)
	}

	// O mesmo pacote com só um dos layouts.
	partial := func(format string) (names []string, listed int) {
		w := c.download(ws, "/accounting/packages/"+first["id"].(string)+"/download?format="+format)
		if w.Code != 200 || w.Header().Get("Content-Length") != strconv.Itoa(w.Body.Len()) || !strings.HasSuffix(w.Header().Get("Content-Disposition"), "_layout-"+format+".zip") {
			t.Fatalf("%s: %d %v", format, w.Code, w.Header())
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		content := map[string][]byte{}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(r) // confere o CRC
			if err != nil {
				t.Fatal(err)
			}
			_, name, _ := strings.Cut(f.Name, "/")
			names, content[name] = append(names, name), b
		}
		var man struct {
			Files []struct{ Path, SHA256 string }
		}
		if err := json.Unmarshal(content["manifest.json"], &man); err != nil {
			t.Fatal(err)
		}
		for _, f := range man.Files {
			if sum := sha256.Sum256(content[f.Path]); hex.EncodeToString(sum[:]) != f.SHA256 {
				t.Errorf("%s: %s não confere", format, f.Path)
			}
		}
		if note := "01_Notas_Fiscais/2026-12-24_NFCe-1_Mercado-Ficticio_BRL-3,33.pdf"; format == "sefaz" && !bytes.Equal(content[note], files["01_Notas_Fiscais/Layout_SEFAZ/2026-12-24_NFCe-1_Mercado-Ficticio_BRL-3,33.pdf"]) {
			t.Error("o PDF não é o da SEFAZ")
		}
		return names, len(man.Files)
	}
	for _, format := range []string{"notax", "sefaz"} {
		got, listed := partial(format)
		slices.Sort(got)
		if expected := slices.DeleteFunc(slices.Clone(want), func(n string) bool { return strings.Contains(n, "Layout_SEFAZ") }); !slices.Equal(got, expected) || listed != len(got)-1 {
			t.Errorf("%s: %v", format, got)
		}
	}
	c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/accounting/packages/"+first["id"].(string)+"/download?format=x", nil))

	// Mês fechado: correções manuais são recusadas, capturas não se perdem.
	c.expect(409, "PERIOD_CLOSED", c.in(ws, "PATCH", manual, m{"version": 3, "notes": "x"}))
	c.expect(201, "", c.capture(ws, "access_key", key("13", 3, "1")))
	c.expect(200, "", c.upload(ws, nfceXML(key("13", 2, "1"), 2, true)))
	if n := c.period(ws)["changedAfterClosing"]; n != 2.0 { // uma nova e uma completada
		t.Errorf("changedAfterClosing = %v", n)
	}
	if again, _ := c.unzip(ws, first); !bytes.Equal(again["02_Planilhas/documentos.csv"], files["02_Planilhas/documentos.csv"]) {
		t.Error("o pacote entregue mudou")
	}

	r = c.expect(200, "", c.in(ws, "POST", path+"/reopen", nil))
	if r.str("status") != "open" || r.body["closedAt"] != nil || r.body["changedAfterClosing"] != 0.0 {
		t.Errorf("%v", r.body)
	}
	c.expect(409, "PERIOD_OPEN", c.in(ws, "POST", path+"/reopen", nil))
	c.expect(200, "", c.closePeriod(ws, path))
	pkgs := c.packages(ws)
	if len(pkgs) != 2 || pkgs[0].(m)["version"] != 2.0 || pkgs[1].(m)["id"] != first["id"] || pkgs[1].(m)["sha256"] != first["sha256"] {
		t.Errorf("%v", pkgs)
	}
	if v2, _ := c.unzip(ws, pkgs[0].(m)); len(e.csv(v2, "documentos.csv")) != 3 {
		t.Error("a versão 2 deve trazer as três notas")
	}

	for _, sql := range []string{`UPDATE accounting_packages SET version = 9`, `UPDATE accounting_package_documents SET document_version = 9`} {
		if _, err := e.pool.Exec(context.Background(), sql); err == nil {
			t.Errorf("o banco aceitou: %s", sql)
		}
	}
	actions := map[string]int{}
	for _, x := range c.expect(200, "", c.in(ws, "GET", "/audit-logs?limit=100", nil)).items() {
		actions[x.(m)["action"].(string)]++
	}
	if actions["period.closed"] != 2 || actions["period.reopened"] != 1 || actions["package.downloaded"] != 5 {
		t.Error(actions)
	}
}

func TestSimultaneousClose(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := c.periodPath(ws)
	rev := c.review(ws, path)["revision"]
	statuses := make([]int, 6)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() { statuses[i] = c.in(ws, "POST", path+"/close", m{"revision": rev}).status })
	}
	wg.Wait()
	slices.Sort(statuses)
	c.runClosings()
	if statuses[0] != 202 || statuses[1] != 409 || statuses[5] != 409 {
		t.Errorf("só um fechamento pode vencer: %v", statuses)
	}
	if len(c.packages(ws)) != 1 || e.storedFiles() != 2 { // XML e pacote
		t.Errorf("%d pacotes, %d arquivos", len(c.packages(ws)), e.storedFiles())
	}
}

// Fechar e editar ao mesmo tempo nunca deixa uma edição fora do pacote sem aviso.
func TestCloseRacesWithReview(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	path := "/nfce/documents/" + doc(c.capture(ws, "access_key", key("13", 1, "1")).body)["id"].(string)
	period := c.periodPath(ws)
	version := 1
	for i := range 8 {
		rev := c.review(ws, period)["revision"]
		var closed, edited response
		var wg sync.WaitGroup
		wg.Go(func() { closed = c.in(ws, "POST", period+"/close", m{"revision": rev, "acknowledgePending": true}) })
		wg.Go(func() { edited = c.in(ws, "PATCH", path, m{"version": version, "notes": fmt.Sprint(i)}) })
		wg.Wait()
		if closed.status == 202 {
			c.expect(409, "PERIOD_CLOSING", c.in(ws, "PATCH", path, m{"version": version, "notes": "tarde"}))
			c.runClosings()
			closed.status = c.in(ws, "GET", period, nil).status
		}
		if (closed.status == 200) == (edited.status == 200) || max(closed.status, edited.status) != 409 {
			t.Fatalf("rodada %d: fechar %d %s, editar %d %s", i, closed.status, closed.code(), edited.status, edited.code())
		}
		if edited.status == 200 {
			version++
		} else {
			c.expect(200, "", c.in(ws, "POST", period+"/reopen", nil))
		}
	}
}

func TestAccountingPermissions(t *testing.T) {
	e := setup(t)
	a, b, viewer := e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": viewer.email, "role": "viewer"}))
	a.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := a.periodPath(ws)
	viewer.expect(403, "FORBIDDEN", viewer.closePeriod(ws, path))
	viewer.expect(403, "FORBIDDEN", viewer.in(ws, "POST", "/fiscal-periods", m{"competence": "2026-01"}))
	a.expect(200, "", a.closePeriod(ws, path))
	viewer.expect(403, "FORBIDDEN", viewer.in(ws, "POST", path+"/reopen", nil))
	pkg := viewer.packages(ws)[0].(m)
	viewer.unzip(ws, pkg)

	pkgPath := "/accounting/packages/" + pkg["id"].(string)
	for _, target := range []string{ws, b.workspace()} {
		for _, p := range []string{path, path + "/summary", pkgPath, pkgPath + "/download"} {
			b.expect(404, "NOT_FOUND", b.in(target, "GET", p, nil))
		}
		b.expect(404, "NOT_FOUND", b.in(target, "POST", path+"/close", m{"revision": "x"}))
		b.expect(404, "NOT_FOUND", b.in(target, "POST", path+"/reopen", nil))
	}
	own := b.workspace()
	if len(b.packages(own)) != 0 || len(b.expect(200, "", b.in(own, "GET", "/accounting/packages?periodId="+pkg["periodId"].(string), nil)).items()) != 0 {
		t.Error("pacote de outro workspace listado")
	}
	b.expect(400, "VALIDATION_FAILED", b.in(own, "GET", "/accounting/packages?periodId=x", nil))
}

func TestPackageStorageFailures(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := c.periodPath(ws)
	var original string
	var content []byte
	filepath.Walk(e.files, func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			original = p
			content, _ = os.ReadFile(p)
		}
		return nil
	})
	// Um XML adulterado impede o fechamento e não deixa arquivo parcial.
	os.WriteFile(original, []byte("adulterado"), 0o600)
	if r := c.closePeriod(ws, path); r.str("status") != "open" || r.str("closingError") == "" || len(c.packages(ws)) != 0 || e.storedFiles() != 1 {
		t.Errorf("falha deixou rastros: %d arquivos", e.storedFiles())
	}
	os.WriteFile(original, content, 0o600)
	c.expect(200, "", c.closePeriod(ws, path))

	filepath.Walk(e.files, func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() && p != original {
			return os.WriteFile(p, []byte("adulterado"), 0o600)
		}
		return nil
	})
	c.expect(500, "INTERNAL_ERROR", c.in(ws, "GET", "/accounting/packages/"+c.packages(ws)[0].(m)["id"].(string)+"/download", nil))
}

func TestDeleteDocument(t *testing.T) {
	e := setup(t)
	c, other := e.register(), e.register()
	ws, k := c.workspace(), key("13", 1, "1")
	xml := nfceXML(k, 1, true)
	c.upload(ws, xml)
	list := func() []any { return c.expect(200, "", c.in(ws, "GET", "/nfce/documents", nil)).items() }
	path := "/nfce/documents/" + list()[0].(m)["id"].(string)

	other.expect(404, "NOT_FOUND", other.in(other.workspace(), "DELETE", path, nil))
	c.expect(204, "", c.in(ws, "DELETE", path, nil))
	c.expect(404, "NOT_FOUND", c.in(ws, "DELETE", path, nil))
	if len(list()) != 0 || e.storedFiles() != 0 {
		t.Fatal("a nota ou o XML continuam guardados")
	}

	// Pode ser capturada de novo. Com o mês fechado, não é apagada.
	c.upload(ws, xml)
	path = "/nfce/documents/" + list()[0].(m)["id"].(string)
	period := c.periodPath(ws)
	c.expect(200, "", c.closePeriod(ws, period))
	c.expect(409, "PERIOD_CLOSED", c.in(ws, "DELETE", path, nil))
	before, _ := c.unzip(ws, c.packages(ws)[0].(m))

	// Reaberto, a nota sai, mas o pacote entregue e o XML dele ficam.
	c.expect(200, "", c.in(ws, "POST", period+"/reopen", nil))
	c.expect(204, "", c.in(ws, "DELETE", path, nil))
	after, _ := c.unzip(ws, c.packages(ws)[0].(m))
	if len(list()) != 0 || len(before) != len(after) || e.storedFiles() != 2 {
		t.Errorf("%d notas, %d arquivos", len(list()), e.storedFiles())
	}
	c.expect(200, "", c.upload(ws, xml))
	deleted := 0
	for _, x := range c.expect(200, "", c.in(ws, "GET", "/audit-logs?limit=100", nil)).items() {
		if x.(m)["action"] == "document.deleted" {
			deleted++
		}
	}
	if len(list()) != 1 || deleted != 2 {
		t.Errorf("%d notas, %d exclusões na auditoria", len(list()), deleted)
	}
}

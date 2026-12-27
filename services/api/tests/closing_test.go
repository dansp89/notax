package tests

import (
	"archive/zip"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// multiply copia a única nota do workspace até haver n, com itens, partes e pagamentos.
func (e *env) multiply(ws string, n int) {
	e.Helper()
	const newID = `'01K0000000' || upper(left(replace(gen_random_uuid()::text, '-', ''), 16))`
	for _, sql := range []string{
		`CREATE TABLE copies AS SELECT ` + newID + ` AS id, g FROM generate_series(2, $2::int) g WHERE $1::text <> ''`,
		`INSERT INTO fiscal_documents SELECT r.* FROM copies c, fiscal_documents d,
			jsonb_populate_record(d, jsonb_build_object('id', c.id, 'number', c.g, 'access_key', left(d.access_key, 34) || lpad(c.g::text, 10, '0'),
				'issue_date', to_char(date '2026-12-01' + c.g % 28, 'YYYY-MM-DD'))) r WHERE d.workspace_id = $1 AND $2::int > 0 AND d.number = 1`,
	} {
		if _, err := e.pool.Exec(context.Background(), sql, ws, n); err != nil {
			e.Fatal(err)
		}
	}
	for _, table := range []string{"fiscal_parties", "fiscal_document_items", "fiscal_payments"} {
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO `+table+` SELECT r.* FROM copies c, `+table+` x,
			jsonb_populate_record(x, jsonb_build_object('id', `+newID+`, 'document_id', c.id)) r WHERE x.document_id = (SELECT id FROM fiscal_documents WHERE number = 1)`); err != nil {
			e.Fatal(err)
		}
	}
	if _, err := e.pool.Exec(context.Background(), `ANALYZE`); err != nil {
		e.Fatal(err)
	}
}

// Vários blocos: nada se perde, se repete ou sai da ordem.
func TestCloseManyDocuments(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	const n = 450
	e.multiply(ws, n)
	path := c.periodPath(ws)
	if r := c.expect(200, "", c.closePeriod(ws, path)); r.str("status") != "closed" || r.body["changedAfterClosing"] != 0.0 {
		t.Fatalf("%v", r.body)
	}
	files, manifest := c.unzip(ws, c.packages(ws)[0].(m))
	if len(files) != 2*n+8 || manifest["summary"].(m)["documentCount"] != float64(n) {
		t.Errorf("%d arquivos, resumo %v", len(files), manifest["summary"])
	}
	rows := e.csv(files, "documentos.csv")
	seen, last := map[string]bool{}, ""
	for _, r := range rows {
		day := r[0][6:] + r[0][3:5] + r[0][:2]
		if day < last || seen[r[1]] {
			t.Fatalf("fora de ordem ou repetida: %v", r)
		}
		seen[r[1]], last = true, day
	}
	if len(rows) != n || len(e.csv(files, "itens.csv")) != n {
		t.Errorf("%d notas, %d itens", len(rows), len(e.csv(files, "itens.csv")))
	}
	if got := e.count(`SELECT count(*) FROM accounting_package_documents p JOIN fiscal_documents d ON d.id = p.document_id WHERE p.document_version = d.version AND p.snapshot->'document'->>'number' = d.number::text`); got != n {
		t.Errorf("%d cópias", got)
	}
	if e.count(`SELECT max(position) FROM accounting_package_documents`) != n || e.count(`SELECT count(DISTINCT position) FROM accounting_package_documents`) != n {
		t.Error("posições repetidas ou faltando")
	}
}

func (c *client) requestClose(ws, path string) response {
	c.Helper()
	return c.expect(202, "", c.in(ws, "POST", path+"/close", m{"revision": c.review(ws, path)["revision"], "acknowledgePending": true}))
}

func TestClosingCanBeCancelled(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := c.periodPath(ws)
	c.requestClose(ws, path)
	c.expect(409, "PERIOD_CLOSING", c.closePeriod(ws, path))
	document := "/nfce/documents/" + c.expect(200, "", c.in(ws, "GET", "/nfce/documents", nil)).items()[0].(m)["id"].(string)
	c.expect(409, "PERIOD_CLOSING", c.in(ws, "DELETE", document, nil))
	if r := c.expect(200, "", c.in(ws, "POST", path+"/reopen", nil)); r.str("status") != "open" {
		t.Errorf("%v", r.body)
	}
	c.runClosings()
	if c.period(ws)["status"] != "open" || len(c.packages(ws)) != 0 || e.storedFiles() != 1 {
		t.Error("o cancelamento deixou rastros")
	}
	c.expect(200, "", c.closePeriod(ws, path))
	if p := c.packages(ws); len(p) != 1 || p[0].(m)["version"] != 1.0 {
		t.Errorf("%v", p)
	}
}

// Uma nota que chega entre a confirmação e a geração não entra sem ser conferida.
func TestClosingStopsWhenNotesChange(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := c.periodPath(ws)
	c.requestClose(ws, path)
	c.expect(201, "", c.capture(ws, "access_key", key("13", 2, "1")))
	c.runClosings()
	p := c.period(ws)
	if msg, _ := p["closingError"].(string); p["status"] != "open" || !strings.Contains(msg, "mudaram") || len(c.packages(ws)) != 0 {
		t.Errorf("%v", p)
	}
	if r := c.expect(200, "", c.closePeriod(ws, path)); r.str("status") != "closed" || r.body["closingError"] != nil {
		t.Errorf("%v", r.body)
	}
}

func TestClosingFailureReopensPeriod(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	path := c.periodPath(ws)
	c.requestClose(ws, path)
	if err := filepath.WalkDir(e.files, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.WriteFile(p, []byte("corrompido"), 0o600)
	}); err != nil {
		t.Fatal(err)
	}
	c.runClosings()
	if p := c.period(ws); p["status"] != "open" || p["closingError"] == nil || strings.Contains(p["closingError"].(string), "integridade") {
		t.Errorf("%v", p)
	}
	if e.storedFiles() != 1 || e.count(`SELECT count(*) FROM accounting_package_documents`) != 0 || e.count(`SELECT count(*) FROM jobs WHERE kind = 'accounting.close' AND status = 'pending'`) != 0 {
		t.Error("a falha deixou rastros")
	}
}

// Reiniciar o servidor no meio devolve o trabalho à fila, e ele recomeça do zero.
func TestClosingSurvivesRestart(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	e.multiply(ws, 3000)
	path := c.periodPath(ws)
	c.requestClose(ws, path)
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		for ctx.Err() == nil {
			var done int
			if e.pool.QueryRow(ctx, `SELECT closing_done FROM fiscal_periods`).Scan(&done) == nil && done > 0 {
				stop()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	if _, err := e.app.Closings.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil {
		t.Fatal("a geração terminou antes da interrupção")
	}
	if p := c.period(ws); p["status"] != "closing" || p["closingError"] != nil || e.storedFiles() != 1 {
		t.Fatalf("%v, %d arquivos", p, e.storedFiles())
	}
	c.runClosings()
	if p := c.period(ws); p["status"] != "closed" || len(c.packages(ws)) != 1 || e.count(`SELECT count(*) FROM accounting_package_documents`) != 3000 {
		t.Errorf("%v", p)
	}
}

// Medição, fora da rotina: NOTAX_SCALE=100000 scripts/test-api.sh -run TestClosingScale -v
func TestClosingScale(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("NOTAX_SCALE"))
	if n == 0 {
		t.Skip("defina NOTAX_SCALE")
	}
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	e.multiply(ws, n)
	path := c.periodPath(ws)
	start := time.Now()
	c.requestClose(ws, path)
	t.Logf("pedido aceito em %v", time.Since(start))
	var peak atomic.Uint64
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		for ctx.Err() == nil {
			var s runtime.MemStats
			runtime.ReadMemStats(&s)
			peak.Store(max(peak.Load(), s.HeapInuse))
			time.Sleep(50 * time.Millisecond)
		}
	}()
	start = time.Now()
	c.runClosings()
	took := time.Since(start)
	stop()
	p := c.period(ws)
	if p["status"] != "closed" {
		t.Fatalf("%v", p)
	}
	var file string
	var size int64
	if err := e.pool.QueryRow(context.Background(), `SELECT storage_key, size_bytes FROM accounting_packages`).Scan(&file, &size); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(filepath.Join(e.files, file))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2*n+8 {
		t.Errorf("%d arquivos no ZIP", len(z.File))
	}
	t.Logf("%d notas em %v, ZIP de %d MB, pico de memória %d MB", n, took.Round(time.Millisecond), size>>20, peak.Load()>>20)
}

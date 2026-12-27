package tests

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"notax/api/internal/demo"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/storage"
)

func TestDemo(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.verified() // conta e workspace reais, que precisam continuar iguais
	ws := c.workspace()
	k := key("13", 1, "1")
	c.expect(200, "", c.upload(ws, nfceXML(k, 1, true)))
	e.exec(`UPDATE system_settings SET value = 'true' WHERE key = 'nfce.sefaz_lookup'`)

	files, err := storage.OpenLocal(e.files)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	d, err := demo.New(ctx, config.Config{AppURL: "https://notax.test", AppSecret: "chave-usada-somente-nos-testes-da-api"}, e.pool, e.cache, files)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var b strings.Builder
		rows, err := e.pool.Query(ctx, `
			SELECT table_name || ' ' || (xpath('/row/n/text()', query_to_xml('SELECT count(*) AS n FROM ' || quote_ident(table_name), false, true, '')))[1]::text
			FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		_ = fs.WalkDir(os.DirFS(e.files), ".", func(path string, _ fs.DirEntry, _ error) error {
			b.WriteString(path + "\n")
			return nil
		})
		return b.String()
	}
	before := snapshot()
	jobs := e.count(`SELECT count(*) FROM jobs`)
	mails := len(e.mail.sent)

	out, err := d.Create(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Create(ctx, ""); err != demo.ErrExists {
		t.Errorf("criar duas vezes: %v", err)
	}
	e.runJobs()
	if e.count(`SELECT count(*) FROM jobs`) != jobs || len(e.mail.sent) != mails {
		t.Error("o demo agendou uma consulta ou um e-mail")
	}
	const own = ` FROM fiscal_documents d JOIN workspaces w ON w.id = d.workspace_id JOIN users u ON u.id = w.created_by WHERE u.email LIKE '%@demo.notax.example'`
	for name, sql := range map[string]string{
		"quatro origens":       `SELECT count(DISTINCT d.data_source) - 3` + own,
		"três situações":       `SELECT count(DISTINCT d.fiscal_status) - 2` + own,
		"três etapas":          `SELECT count(DISTINCT d.processing_status) - 2` + own,
		"dois modelos":         `SELECT count(DISTINCT d.model) - 1` + own,
		"avisos":               `SELECT count(DISTINCT d.warnings) - 2` + own,
		"dados manuais":        `SELECT count(*)` + own + ` AND d.manual_fields <> '[]'`,
		"consultas":            `SELECT count(DISTINCT status || COALESCE(error, '')) - 3 FROM fiscal_lookups`,
		"meses abertos":        `SELECT count(*) - 2 FROM fiscal_periods WHERE status = 'open'`,
		"meses fechados":       `SELECT count(*) - 3 FROM fiscal_periods WHERE status = 'closed'`,
		"segunda versão":       `SELECT count(*) FROM accounting_packages WHERE version = 2`,
		"nenhuma no futuro":    `SELECT (NOT EXISTS (SELECT 1` + own + ` AND (d.issued_at > now() OR d.created_at > now())))::int`,
		"sem poder de sistema": `SELECT (NOT EXISTS (SELECT 1 FROM users WHERE email LIKE '%@demo.notax.example' AND system_role IS NOT NULL))::int`,
	} {
		if e.count(sql) < 1 {
			t.Errorf("faltou: %s", name)
		}
	}

	owner := e.client()
	owner.token = owner.expect(200, "", owner.do("POST", "/auth/login", m{"email": "proprietaria@" + demo.Domain, "password": out.Password, "clientType": "mobile"})).str("token")
	shop := ""
	for _, w := range owner.expect(200, "", owner.do("GET", "/workspaces", nil)).items() {
		if w.(m)["name"] == "Mercearia Demo" {
			shop = w.(m)["id"].(string)
		}
	}
	statuses := map[any]bool{}
	for _, s := range owner.shares(shop) {
		statuses[s.(m)["status"]] = true
	}
	if len(statuses) != 5 {
		t.Errorf("links: %v", statuses)
	}
	_, token, _ := strings.Cut(out.ShareURL, "#token=")
	portal := e.client()
	portal.expect(200, "", portal.do("POST", "/public/share-sessions", m{"token": token}))
	for local, enters := range map[string]bool{"suspenso": false, "leitor": true} {
		x := e.client()
		r := x.do("POST", "/auth/login", m{"email": local + "@" + demo.Domain, "password": out.Password})
		if (r.status == 200) != enters {
			t.Errorf("%s: %d", local, r.status)
		}
	}

	// Uma nota incluída por uma conta real no demo não some sem aviso.
	e.exec(`UPDATE fiscal_documents SET created_by = (SELECT id FROM users WHERE email = $1) WHERE id = (SELECT max(id) FROM fiscal_documents WHERE workspace_id = $2)`, c.email, shop)
	if _, err := d.Remove(ctx, false); err == nil {
		t.Error("apagou a nota de uma conta real")
	}
	if _, err := d.Remove(ctx, true); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(); after != before {
		t.Errorf("sobrou algo do demo.\nantes:\n%s\ndepois:\n%s", before, after)
	}
}

func TestDemoAdmin(t *testing.T) {
	e := setupEmpty(t)
	dev, a := e.develop(), e.verified()
	super := a.expect(200, "", a.do("GET", "/auth/me", nil)).str("id")
	denied := func(code string) {
		t.Helper()
		a.expect(403, code, a.do("GET", "/platform/demo", nil))
		a.expect(403, code, a.do("POST", "/platform/demo", m{}))
		a.expect(403, code, a.do("DELETE", "/platform/demo", nil))
	}
	denied("FORBIDDEN")
	dev.expect(200, "", dev.do("PUT", "/platform/users/"+super+"/super-admin", m{"enabled": true}))
	denied("DEVELOP_REQUIRED")
	anon := e.client()
	anon.expect(401, "UNAUTHENTICATED", anon.do("POST", "/platform/demo", m{}))

	users := func() float64 {
		t.Helper()
		return dev.expect(200, "", dev.do("GET", "/platform/demo", nil)).body["users"].(float64)
	}
	dev.expect(400, "VALIDATION_FAILED", dev.do("POST", "/platform/demo", m{"password": "curta"}))
	if users() != 0 {
		t.Error("a senha recusada criou contas")
	}

	// Dois pedidos juntos: um cria, e o outro não desfaz o que o primeiro fez.
	got := make(chan response, 2)
	for range 2 {
		go func() { got <- dev.do("POST", "/platform/demo", m{"password": "demo-senha-123"}) }()
	}
	first, second := <-got, <-got
	if first.status > second.status {
		first, second = second, first
	}
	if first.status != 200 || second.status != 409 || users() == 0 {
		t.Fatalf("%d e %d, %v contas", first.status, second.status, users())
	}
	login := func(password string, status int) {
		t.Helper()
		x := e.client()
		if r := x.do("POST", "/auth/login", m{"email": "leitor@" + demo.Domain, "password": password}); r.status != status {
			t.Errorf("entrar: %d, esperado %d", r.status, status)
		}
	}
	login("demo-senha-123", 200)
	dev.expect(409, "DEMO_EXISTS", dev.do("POST", "/platform/demo", m{}))
	dev.expect(400, "VALIDATION_FAILED", dev.do("POST", "/platform/demo", m{"password": "curta", "replace": true}))
	login("demo-senha-123", 200) // a recusa não apagou nada

	e.exec(`UPDATE fiscal_documents SET created_by = (SELECT id FROM users WHERE email = $1) WHERE id = (SELECT max(id) FROM fiscal_documents)`, a.email)
	dev.expect(409, "DEMO_HAS_REAL_NOTES", dev.do("DELETE", "/platform/demo", nil))
	dev.expect(409, "DEMO_HAS_REAL_NOTES", dev.do("POST", "/platform/demo", m{"replace": true}))
	r := dev.expect(200, "", dev.do("POST", "/platform/demo", m{"replace": true, "force": true}))
	login("demo-senha-123", 401)
	login(r.str("password"), 200)
	dev.expect(200, "", dev.do("DELETE", "/platform/demo", nil))
	dev.expect(200, "", dev.do("DELETE", "/platform/demo", nil)) // sem demo, nada a fazer
	if users() != 0 || e.count(`SELECT count(*) FROM fiscal_documents`) != 0 {
		t.Error("sobrou algo do demo")
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action LIKE 'demo.%'`); n != 3 {
		t.Errorf("%d registros na auditoria", n)
	}
}

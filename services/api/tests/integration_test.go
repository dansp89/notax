// Package tests exercita a API por HTTP com PostgreSQL e Dragonfly reais.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"notax/api/internal/app"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/mailer"
	"notax/api/internal/infrastructure/storage"
)

const password = "senha-de-teste-123"

const testSecret = "chave-usada-somente-nos-testes-da-api"

type fakeMail struct {
	mu   sync.Mutex
	sent map[string][]string
	fail bool

	server config.SMTP
	last   mailer.Message
}

func (m *fakeMail) Send(_ context.Context, server config.SMTP, to string, msg mailer.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.server, m.last = server, msg
	if m.fail {
		return errors.New("SMTP fora do ar")
	}
	m.sent[to] = append(m.sent[to], msg.Text)
	return nil
}

func (m *fakeMail) Check(_ context.Context, server config.SMTP) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.server = server
	if m.fail {
		return &mailer.Failure{Message: "Não foi possível conectar.", Err: errors.New("fora do ar")}
	}
	return nil
}

type env struct {
	*testing.T
	app   *app.App
	pool  *pgxpool.Pool
	cache *redis.Client
	mail  *fakeMail
	pages *fakePages
	sefaz *fakeSEFAZ
	photo *fakeReader
	files string
}

// setup entrega uma instalação já concluída, com uma conta develop sem workspace.
func setup(t *testing.T) *env {
	t.Helper()
	e := setupEmpty(t)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO users (id, name, email, password_hash, system_role) VALUES ($1, 'Develop', 'develop@notax.test', 'x', 'develop')`, identity.New()); err != nil {
		t.Fatal(err)
	}
	// O padrão é convidar; TestMembersJoinByInvite confere isso.
	e.exec(`UPDATE system_settings SET value = 'true' WHERE key = 'workspace.direct_add'`)
	return e
}

// setupEmpty cria um banco exclusivo por teste, o que permite execução paralela.
func setupEmpty(t *testing.T) *env {
	t.Helper()
	t.Parallel()
	dsn, dragonfly := os.Getenv("NOTAX_TEST_DATABASE_URL"), os.Getenv("NOTAX_TEST_DRAGONFLY_ADDR")
	if dsn == "" || dragonfly == "" {
		t.Skip("defina NOTAX_TEST_DATABASE_URL e NOTAX_TEST_DRAGONFLY_ADDR")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := "notax_test_" + strings.ToLower(identity.New().String())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := database.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewClient(&redis.Options{Addr: dragonfly})
	t.Cleanup(func() {
		cache.Close()
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
		admin.Close(ctx)
	})
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	mail, pages, national := &fakeMail{sent: map[string][]string{}}, &fakePages{}, &fakeSEFAZ{}
	reader := &fakeReader{}
	dir := t.TempDir()
	files, err := storage.OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { files.Close() })
	a, err := app.New(ctx, config.Config{AppURL: "https://notax.test", AppSecret: testSecret, TrustProxy: true, CertificateRoots: testRoots()}, pool, cache, mail, files, pages, national, &http.Client{Transport: reader})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t, a, pool, cache, mail, pages, national, reader, dir}
}

type response struct {
	status int
	body   map[string]any
	header http.Header
}

func (r response) code() string {
	e, _ := r.body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func (r response) str(k string) string { s, _ := r.body[k].(string); return s }

type client struct {
	*env
	ip, token, email string
}

func (e *env) client() *client {
	// Um "IP" único por cliente isola os contadores de rate limit entre testes.
	id := identity.New().String()
	hex := func(s string) string {
		var b strings.Builder
		for _, c := range s {
			b.WriteByte("0123456789abcdef"[c%16])
		}
		return b.String()
	}(id[len(id)-16:])
	return &client{env: e, ip: "2001:db8:" + hex[:4] + ":" + hex[4:8] + ":" + hex[8:12] + ":" + hex[12:] + "::1"}
}

func (c *client) do(method, path string, body any, headers ...string) response {
	c.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, "https://notax.test"+app.Prefix+path, rd)
	r.Header.Set("X-Forwarded-For", c.ip)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(w, r)
	res := response{status: w.Code, header: w.Header()}
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &res.body); err != nil {
			c.Fatalf("resposta não é JSON: %s", w.Body)
		}
	}
	return res
}

func (c *client) expect(status int, code string, r response) response {
	c.Helper()
	if r.status != status || r.code() != code {
		c.Fatalf("esperado %d %q, recebido %d %v", status, code, r.status, r.body)
	}
	return r
}

type m = map[string]any

func (e *env) register() *client {
	e.Helper()
	c := e.client()
	c.email = strings.ToLower(identity.New().String()) + "@exemplo.com"
	r := c.expect(201, "", c.do("POST", "/auth/register", m{"name": "Pessoa Teste", "email": c.email, "password": password, "clientType": "mobile"}))
	c.token = r.str("token")
	return c
}

func (e *env) verified() *client {
	c := e.register()
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET email_verified_at = now() WHERE email = $1`, c.email); err != nil {
		e.Fatal(err)
	}
	return c
}

func (e *env) runJobs() {
	e.Helper()
	for {
		worked, err := e.app.Worker.RunOne(context.Background())
		if err != nil {
			e.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func (e *env) count(sql string, args ...any) (n int) {
	e.Helper()
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.Fatal(err)
	}
	return n
}

var linkToken = regexp.MustCompile(`#token=([\w-]+)`)

func (c *client) mailedToken(page string) string {
	c.Helper()
	c.mail.mu.Lock()
	defer c.mail.mu.Unlock()
	msgs := c.mail.sent[c.email]
	for _, b := range slices.Backward(msgs) {
		if strings.Contains(b, "https://notax.test/"+page+"#") {
			return linkToken.FindStringSubmatch(b)[1]
		}
	}
	c.Fatalf("nenhum e-mail com %s", page)
	return ""
}

func (c *client) workspace() string {
	c.Helper()
	items := c.expect(200, "", c.do("GET", "/workspaces", nil)).body["items"].([]any)
	return items[0].(m)["id"].(string)
}

func TestWebSessionCookie(t *testing.T) {
	e := setup(t)
	c := e.client()
	r := c.expect(201, "", c.do("POST", "/auth/register", m{"name": "Ana", "email": "Ana@Exemplo.com", "password": password}))
	if _, leaked := r.body["token"]; leaked {
		t.Fatal("o token não pode ir no corpo para clientes web")
	}
	cookie := r.header.Get("Set-Cookie")
	for _, attr := range []string{"__Host-notax_session=", "Path=/", "HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(cookie, attr) {
			t.Errorf("cookie sem %s", attr)
		}
	}
	if strings.Contains(cookie, "Domain") {
		t.Error("cookie __Host- não pode ter Domain")
	}
	pair, _, _ := strings.Cut(cookie, ";")
	me := c.expect(200, "", c.do("GET", "/auth/me", nil, "Cookie", pair))
	if me.str("email") != "ana@exemplo.com" {
		t.Errorf("e-mail não normalizado: %v", me.body)
	}
	c.expect(403, "CROSS_ORIGIN_BLOCKED", c.do("POST", "/auth/logout", nil, "Cookie", pair, "Sec-Fetch-Site", "cross-site"))
	c.expect(403, "CROSS_ORIGIN_BLOCKED", c.do("POST", "/auth/logout", nil, "Cookie", pair, "Origin", "https://outro.test"))
	c.expect(204, "", c.do("POST", "/auth/logout", nil, "Cookie", pair, "Sec-Fetch-Site", "same-origin"))
	c.expect(401, "UNAUTHENTICATED", c.do("GET", "/auth/me", nil, "Cookie", pair))
}

func TestSecretsAreHashed(t *testing.T) {
	e := setup(t)
	c := e.register()
	if n := e.count(`SELECT count(*) FROM users WHERE password_hash LIKE '$argon2id$%'`); n != 1 {
		t.Error("senha sem Argon2id")
	}
	if n := e.count(`SELECT count(*) FROM user_sessions WHERE token_hash = convert_to($1, 'UTF8')`, c.token); n != 0 {
		t.Error("token gravado em claro")
	}
	if n := e.count(`SELECT count(*) FROM jobs WHERE payload::text ILIKE '%token%'`); n != 0 {
		t.Error("token gravado na fila")
	}
}

func TestSimultaneousRegistration(t *testing.T) {
	e := setup(t)
	statuses := make([]int, 8)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = e.client().do("POST", "/auth/register", m{"name": "Ana", "email": "ana@exemplo.com", "password": password}).status
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != 201 || statuses[1] != 409 || statuses[7] != 409 {
		t.Errorf("esperado um 201 e sete 409: %v", statuses)
	}
	if n := e.count(`SELECT count(*) FROM workspaces`); n != 1 {
		t.Errorf("%d workspaces criados", n)
	}
}

func TestLoginAndRateLimit(t *testing.T) {
	e := setup(t)
	c := e.register()
	anon := e.client()
	anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": strings.ToLower(identity.New().String()) + "@exemplo.com", "password": password}))
	anon.expect(200, "", anon.do("POST", "/auth/login", m{"email": c.email, "password": password}))
	for range 9 {
		anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": c.email, "password": "errada"}))
	}
	r := anon.expect(429, "RATE_LIMITED", anon.do("POST", "/auth/login", m{"email": c.email, "password": password}))
	if r.header.Get("Retry-After") == "" {
		t.Error("sem Retry-After")
	}
	// Outro endereço continua podendo entrar: o ataque não bloqueia a conta.
	other := e.client()
	other.expect(200, "", other.do("POST", "/auth/login", m{"email": c.email, "password": password}))
}

func TestRateLimitWithoutDragonfly(t *testing.T) {
	e := setup(t)
	c := e.register()
	e.cache.Close()
	anon := e.client()
	for range 10 {
		anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": c.email, "password": "errada"}))
	}
	anon.expect(429, "RATE_LIMITED", anon.do("POST", "/auth/login", m{"email": c.email, "password": password}))
}

func TestSessions(t *testing.T) {
	e := setup(t)
	a, b := e.register(), e.register()
	old := *a
	a.token = a.expect(200, "", a.do("POST", "/auth/refresh", nil)).str("token")
	old.expect(401, "UNAUTHENTICATED", old.do("GET", "/auth/me", nil))
	a.expect(200, "", a.do("GET", "/auth/me", nil))

	second := e.client()
	second.token = second.expect(200, "", second.do("POST", "/auth/login", m{"email": a.email, "password": password, "clientType": "mobile"})).str("token")
	items := a.expect(200, "", a.do("GET", "/auth/sessions", nil)).body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("%d sessões", len(items))
	}
	id := items[0].(m)["id"].(string)
	b.expect(404, "NOT_FOUND", b.do("DELETE", "/auth/sessions/"+id, nil))
	second.expect(200, "", second.do("GET", "/auth/me", nil))
	a.expect(204, "", a.do("DELETE", "/auth/sessions/"+id, nil))
	second.expect(401, "UNAUTHENTICATED", second.do("GET", "/auth/me", nil))

	for _, col := range []string{"idle_expires_at", "absolute_expires_at"} {
		c := e.register()
		if _, err := e.pool.Exec(context.Background(), `UPDATE user_sessions SET `+col+` = now() WHERE user_id = (SELECT id FROM users WHERE email = $1)`, c.email); err != nil {
			t.Fatal(err)
		}
		c.expect(401, "UNAUTHENTICATED", c.do("GET", "/auth/me", nil))
	}
}

func TestPasswordReset(t *testing.T) {
	e := setup(t)
	c := e.register()
	anon := e.client()
	anon.expect(202, "", anon.do("POST", "/auth/password-reset", m{"email": strings.ToLower(identity.New().String()) + "@exemplo.com"}))
	anon.expect(202, "", anon.do("POST", "/auth/password-reset", m{"email": c.email}))
	e.runJobs()
	first := c.mailedToken("redefinir-senha")
	anon.expect(202, "", anon.do("POST", "/auth/password-reset", m{"email": c.email}))
	e.runJobs()
	token := c.mailedToken("redefinir-senha")
	if len(e.mail.sent) != 1 {
		t.Error("e-mail enviado a quem não tem conta")
	}

	confirm := func(token string) response {
		return anon.do("POST", "/auth/password-reset/confirm", m{"token": token, "password": "nova-senha-forte"})
	}
	anon.expect(422, "INVALID_TOKEN", confirm(c.mailedToken("confirmar-email")))
	// Pedir outro link não inutiliza o primeiro, mas usar um deles encerra os dois.
	anon.expect(204, "", confirm(first))
	anon.expect(422, "INVALID_TOKEN", confirm(first))
	anon.expect(422, "INVALID_TOKEN", confirm(token))
	c.expect(401, "UNAUTHENTICATED", c.do("GET", "/auth/me", nil))
	anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": c.email, "password": password}))
	anon.expect(200, "", anon.do("POST", "/auth/login", m{"email": c.email, "password": "nova-senha-forte"}))
}

func TestEmailVerificationAndJobRetry(t *testing.T) {
	e := setup(t)
	e.mail.fail = true
	c := e.register()
	e.runJobs()
	if n := e.count(`SELECT count(*) FROM jobs WHERE status = 'pending' AND attempts = 1 AND run_at > now() AND last_error IS NOT NULL`); n != 1 {
		t.Fatal("o envio com falha deveria ser reagendado")
	}
	e.mail.fail = false
	if _, err := e.pool.Exec(context.Background(), `UPDATE jobs SET run_at = now()`); err != nil {
		t.Fatal(err)
	}
	e.runJobs()
	c.expect(204, "", c.do("POST", "/auth/email-verification/confirm", m{"token": c.mailedToken("confirmar-email")}))
	if me := c.do("GET", "/auth/me", nil); me.body["emailVerified"] != true {
		t.Errorf("%v", me.body)
	}
}

func TestWorkspaceIsolation(t *testing.T) {
	e := setup(t)
	a, b := e.verified(), e.verified()
	ws := a.workspace()
	member := a.do("GET", "/workspaces/"+ws+"/members", nil).body["items"].([]any)[0].(m)["id"].(string)
	base := "/workspaces/" + ws
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{"GET", base, nil}, {"PATCH", base, m{"name": "Invadido"}}, {"GET", base + "/members", nil},
		{"POST", base + "/members", m{"email": b.email, "role": "owner"}},
		{"PATCH", base + "/members/" + member, m{"role": "viewer"}}, {"DELETE", base + "/members/" + member, nil},
	} {
		b.expect(404, "NOT_FOUND", b.do(r.method, r.path, r.body))
		anon := e.client()
		anon.expect(401, "UNAUTHENTICATED", anon.do(r.method, r.path, r.body))
	}
	// Membro de outro workspace usado com o próprio workspace.
	b.expect(404, "NOT_FOUND", b.do("DELETE", "/workspaces/"+b.workspace()+"/members/"+member, nil))
	// Inexistente e alheio são indistinguíveis.
	b.expect(404, "NOT_FOUND", b.do("GET", "/workspaces/"+identity.New().String(), nil))
	b.expect(400, "INVALID_ID", b.do("GET", "/workspaces/1", nil))
}

func TestRoles(t *testing.T) {
	e := setup(t)
	owner, admin, viewer, unverified := e.verified(), e.verified(), e.verified(), e.register()
	members := "/workspaces/" + owner.workspace() + "/members"
	add := func(c *client, email, role string) response {
		return c.do("POST", members, m{"email": email, "role": role})
	}
	ownerID := owner.do("GET", members, nil).body["items"].([]any)[0].(m)["id"].(string)
	owner.expect(422, "USER_NOT_AVAILABLE", add(owner, unverified.email, "member"))
	owner.expect(400, "VALIDATION_FAILED", add(owner, admin.email, "root"))
	owner.expect(201, "", add(owner, admin.email, "admin"))
	owner.expect(409, "ALREADY_MEMBER", add(owner, admin.email, "member"))
	// Só o proprietário define quem acessa.
	admin.expect(403, "FORBIDDEN", add(admin, viewer.email, "viewer"))
	viewerID := owner.expect(201, "", add(owner, viewer.email, "viewer")).str("id")
	admin.expect(403, "FORBIDDEN", admin.do("PATCH", members+"/"+viewerID, m{"role": "member"}))
	admin.expect(200, "", admin.do("GET", members, nil))

	viewer.expect(200, "", viewer.do("GET", members, nil))
	viewer.expect(403, "FORBIDDEN", viewer.do("PATCH", "/workspaces/"+owner.workspace(), m{"name": "X"}))
	viewer.expect(403, "FORBIDDEN", viewer.do("PATCH", members+"/"+viewerID, m{"role": "admin"}))
	viewer.expect(403, "FORBIDDEN", viewer.do("DELETE", members+"/"+ownerID, nil))
	admin.expect(403, "FORBIDDEN", admin.do("DELETE", members+"/"+ownerID, nil))
	admin.expect(403, "FORBIDDEN", admin.do("PATCH", members+"/"+ownerID, m{"role": "viewer"}))
	owner.expect(409, "LAST_OWNER", owner.do("PATCH", members+"/"+ownerID, m{"role": "viewer"}))
	owner.expect(409, "LAST_OWNER", owner.do("DELETE", members+"/"+ownerID, nil))
	viewer.expect(204, "", viewer.do("DELETE", members+"/"+viewerID, nil))
	viewer.expect(404, "NOT_FOUND", viewer.do("GET", members, nil))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action IN ('member.added', 'member.removed')`); n != 3 {
		t.Errorf("%d registros de auditoria", n)
	}
}

func TestOwnersLeavingTogether(t *testing.T) {
	e := setup(t)
	a, b := e.verified(), e.verified()
	members := "/workspaces/" + a.workspace() + "/members"
	idA := a.do("GET", members, nil).body["items"].([]any)[0].(m)["id"].(string)
	idB := a.expect(201, "", a.do("POST", members, m{"email": b.email, "role": "owner"})).str("id")
	var ra, rb response
	var wg sync.WaitGroup
	wg.Go(func() { ra = a.do("DELETE", members+"/"+idA, nil) })
	wg.Go(func() { rb = b.do("DELETE", members+"/"+idB, nil) })
	wg.Wait()
	if ra.status+rb.status != 204+409 {
		t.Errorf("somente um poderia sair: %d e %d", ra.status, rb.status)
	}
}

func TestPagination(t *testing.T) {
	e := setup(t)
	c := e.register()
	for range 4 {
		c.expect(201, "", c.do("POST", "/workspaces", m{"name": "Outro"}))
	}
	seen := map[string]bool{}
	path, pages := "/workspaces?limit=2", 0
	for path != "" {
		r := c.expect(200, "", c.do("GET", path, nil))
		for _, i := range r.body["items"].([]any) {
			seen[i.(m)["id"].(string)] = true
		}
		path, pages = "", pages+1
		if next := r.str("nextCursor"); next != "" {
			path = "/workspaces?limit=2&cursor=" + next
		}
	}
	if len(seen) != 5 || pages != 3 {
		t.Errorf("%d itens em %d páginas", len(seen), pages)
	}
	c.expect(400, "VALIDATION_FAILED", c.do("GET", "/workspaces?limit=0", nil))
	c.expect(400, "VALIDATION_FAILED", c.do("GET", "/workspaces?cursor=2", nil))
}

func TestPrimaryKeysAreULID(t *testing.T) {
	e := setup(t)
	if err := app.Purge(context.Background(), e.pool); err != nil {
		t.Fatal(err)
	}
	// Exceções: a tabela de controle das migrations e CNPJ/CPF (tax_id), que não são IDs de entidade.
	if n := e.count(`
		SELECT count(*) FROM information_schema.columns c
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		  AND (column_name = 'id' OR (column_name LIKE '%\_id' AND column_name NOT LIKE '%tax\_id'))
		  AND domain_name IS DISTINCT FROM 'ulid'`); n != 0 {
		t.Errorf("%d identificadores fora do domínio ulid", n)
	}
	if n := e.count(`
		SELECT count(*) FROM information_schema.tables t
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version' AND NOT EXISTS (
			SELECT 1 FROM information_schema.columns c WHERE c.table_name = t.table_name AND column_name = 'id' AND domain_name = 'ulid')`); n != 0 {
		t.Errorf("%d tabelas sem id ULID", n)
	}
}

func TestRoutesMatchContract(t *testing.T) {
	e := setup(t)
	path := os.Getenv("NOTAX_OPENAPI_FILE")
	if path == "" {
		path = "../../../packages/contracts/openapi.yaml"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var contract []string
	current := ""
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, "components:") {
			break
		}
		if p, ok := strings.CutPrefix(line, "  /"); ok {
			current = "/" + strings.TrimSuffix(p, ":")
		}
		if v := regexp.MustCompile(`^    (get|post|put|patch|delete):$`).FindStringSubmatch(line); v != nil {
			contract = append(contract, strings.ToUpper(v[1])+" "+current)
		}
	}
	routes := slices.Clone(e.app.Routes)
	slices.Sort(contract)
	slices.Sort(routes)
	if !slices.Equal(contract, routes) {
		t.Errorf("contrato e rotas divergem:\ncontrato: %v\nrotas:    %v", contract, routes)
	}
}

package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"notax/api/internal/app"
)

// accountant é um navegador que só tem o link e o e-mail do contador.
type accountant struct {
	*client
	cookie string
}

func (a *accountant) call(method, path string, body any) response {
	a.Helper()
	r := a.do(method, "/public"+path, body, "Cookie", a.cookie)
	if set := r.header.Get("Set-Cookie"); set != "" {
		a.cookie, _, _ = strings.Cut(set, ";")
	}
	return r
}

func (a *accountant) raw(path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", app.Prefix+"/public"+path, nil)
	r.Header.Set("Cookie", a.cookie)
	r.Header.Set("X-Forwarded-For", a.ip)
	w := httptest.NewRecorder()
	a.app.Handler.ServeHTTP(w, r)
	return w
}

const accountantEmail = "contador@exemplo.com"

var mailedCode = regexp.MustCompile(`(?m)^(\d{6})$`)

func (e *env) lastCode() string {
	e.Helper()
	e.runJobs()
	e.mail.mu.Lock()
	defer e.mail.mu.Unlock()
	msgs := e.mail.sent[accountantEmail]
	if len(msgs) == 0 {
		e.Fatal("nenhum código enviado")
	}
	return mailedCode.FindStringSubmatch(msgs[len(msgs)-1])[1]
}

func (e *env) exec(sql string, args ...any) {
	e.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.Fatal(err)
	}
}

// shared fecha um mês com duas notas e devolve o segredo de um link.
func (c *client) shared(ws string, extra m) (pkg m, share m, token string) {
	c.Helper()
	c.expect(200, "", c.upload(ws, nfceXML(key("13", 1, "1"), 1, true)))
	c.capture(ws, "access_key", key("13", 2, "1"))
	c.expect(200, "", c.closePeriod(ws, c.periodPath(ws)))
	pkg = c.packages(ws)[0].(m)
	in := m{"recipientEmail": "Contador@Exemplo.com"}
	for k, v := range extra {
		in[k] = v
	}
	r := c.expect(201, "", c.in(ws, "POST", "/accounting/packages/"+pkg["id"].(string)+"/shares", in))
	url, token, _ := strings.Cut(r.str("url"), "#token=")
	if url != "https://notax.test/contador" || len(token) != 43 {
		c.Fatalf("link inesperado: %s", r.str("url"))
	}
	return pkg, r.body["share"].(m), token
}

func (e *env) open(token string) *accountant {
	e.Helper()
	a := &accountant{client: e.client()}
	r := a.expect(200, "", a.call("POST", "/share-sessions", m{"token": token}))
	if r.str("recipient") != "c•••@exemplo.com" || r.body["authenticated"] != false {
		e.Errorf("%v", r.body)
	}
	return a
}

func (e *env) enter(token string) *accountant {
	e.Helper()
	e.exec(`UPDATE share_links SET otp_requested_at = NULL`)
	a := e.open(token)
	a.expect(202, "", a.call("POST", "/share-otp", nil))
	a.expect(204, "", a.call("POST", "/share-otp/verify", m{"code": e.lastCode()}))
	return a
}

func (c *client) shares(ws string) []any {
	c.Helper()
	return c.expect(200, "", c.in(ws, "GET", "/shares", nil)).items()
}

func TestAccountantPortal(t *testing.T) {
	e := setup(t)
	c := e.verified()
	ws := c.workspace()
	pkg, share, token := c.shared(ws, nil)
	if share["status"] != "active" || share["recipientEmail"] != accountantEmail || share["maxAccesses"] != 10.0 || share["accessCount"] != 0.0 || share["packageVersion"] != 1.0 {
		t.Errorf("%v", share)
	}
	if n := e.count(`SELECT count(*) FROM share_links WHERE token_hash = convert_to($1, 'UTF8')`, token); n != 0 {
		t.Error("segredo gravado em claro")
	}

	a := e.open(token)
	pending := a.cookie
	for _, p := range []string{"", "/documents", "/files", "/download"} {
		a.expect(401, "SHARE_CODE_REQUIRED", a.call("GET", "/accounting-package"+p, nil))
	}
	r := a.expect(202, "", a.call("POST", "/share-otp", nil))
	if r.body["resendAfterSeconds"] != 60.0 || r.body["validForMinutes"] != 5.0 {
		t.Errorf("%v", r.body)
	}
	if r = a.expect(429, "CODE_RECENTLY_SENT", a.call("POST", "/share-otp", nil)); r.header.Get("Retry-After") == "" {
		t.Error("sem Retry-After")
	}
	code := e.lastCode()
	if n := e.count(`SELECT count(*) FROM jobs WHERE payload::text LIKE '%' || $1 || '%'`, code); n != 0 {
		t.Error("código gravado na fila")
	}
	a.expect(400, "VALIDATION_FAILED", a.call("POST", "/share-otp/verify", m{"code": "12"}))
	a.expect(204, "", a.call("POST", "/share-otp/verify", m{"code": code[:3] + " " + code[3:]}))
	if a.cookie == pending {
		t.Error("o token da sessão deve ser trocado após o código")
	}
	if r := a.do("GET", "/public/accounting-package", nil, "Cookie", pending); r.code() != "SHARE_UNAUTHENTICATED" {
		t.Errorf("a sessão anterior ainda vale: %v", r.body)
	}

	// O contador vê o fechamento como ele foi entregue, mesmo que as notas mudem depois.
	path := c.periodPath(ws)
	c.expect(200, "", c.in(ws, "POST", path+"/reopen", nil))
	c.expect(200, "", c.upload(ws, strings.Replace(nfceXML(key("13", 2, "1"), 2, true), "Arroz", "Novidade", 1)))
	c.expect(201, "", c.capture(ws, "access_key", key("13", 3, "1")))
	r = a.expect(200, "", a.call("GET", "/accounting-package", nil))
	if r.str("competence") != "2026-12" || r.str("sha256") != pkg["sha256"] || r.body["summary"].(m)["totalAmount"] != "3.33" || r.str("workspaceName") == "" {
		t.Errorf("%v", r.body)
	}
	first := a.expect(200, "", a.call("GET", "/accounting-package/documents?limit=1", nil))
	second := a.expect(200, "", a.call("GET", "/accounting-package/documents?limit=1&cursor="+first.str("nextCursor"), nil))
	if len(first.items()) != 1 || len(second.items()) != 1 || second.body["nextCursor"] != nil {
		t.Fatalf("%v %v", first.body, second.body)
	}
	full, partial := first.items()[0].(m), second.items()[0].(m)
	if len(full["pending"].([]any)) != 0 || partial["dataSource"] != "access_key" || len(partial["pending"].([]any)) != 3 || full["items"] != nil {
		t.Errorf("%v %v", full, partial)
	}
	d := a.expect(200, "", a.call("GET", "/accounting-package/documents/"+full["id"].(string), nil)).body
	if item := d["items"].([]any)[0].(m); item["description"] != "Arroz" || item["grossAmount"] != "3.33" || item["taxes"].([]any)[0].(m)["amount"] != "0.67" {
		t.Errorf("%v", d)
	}
	files := a.expect(200, "", a.call("GET", "/accounting-package/files", nil)).items()
	if len(files) != 1 || files[0].(m)["documentId"] != full["id"] || d["files"].([]any)[0].(m)["id"] != files[0].(m)["id"] {
		t.Fatalf("%v", files)
	}
	if w := a.raw("/accounting-package/files/" + files[0].(m)["id"].(string)); w.Code != 200 || w.Body.String() != nfceXML(key("13", 1, "1"), 1, true) {
		t.Errorf("XML: %d", w.Code)
	}
	w := a.raw("/accounting-package/download")
	if sum := sha256.Sum256(w.Body.Bytes()); w.Code != 200 || hex.EncodeToString(sum[:]) != pkg["sha256"] || w.Header().Get("Content-Disposition") != "attachment; filename="+pkg["fileName"].(string) {
		t.Errorf("ZIP: %d %v", w.Code, w.Header())
	}

	// Fora do pacote: a nota nova e o XML importado depois do fechamento.
	newer := c.expect(200, "", c.in(ws, "GET", "/nfce/documents", nil)).items()[0].(m)["id"].(string)
	a.expect(404, "NOT_FOUND", a.call("GET", "/accounting-package/documents/"+newer, nil))
	later := c.expect(200, "", c.in(ws, "GET", "/nfce/documents/"+partial["id"].(string)+"/files", nil)).items()[0].(m)["id"].(string)
	a.expect(404, "NOT_FOUND", a.call("GET", "/accounting-package/files/"+later, nil))

	// A sessão do portal não abre nenhuma rota do workspace.
	for _, p := range []string{"/auth/me", "/workspaces", "/shares", "/nfce/documents", "/accounting/packages"} {
		a.expect(401, "UNAUTHENTICATED", a.do("GET", p, nil, "Cookie", a.cookie, "X-Workspace-Id", ws))
	}
	// Reabrir o link com a sessão ativa não conta outro acesso.
	if r := a.expect(200, "", a.call("POST", "/share-sessions", m{"token": token})); r.body["authenticated"] != true {
		t.Errorf("%v", r.body)
	}
	if s := c.shares(ws)[0].(m); s["accessCount"] != 1.0 || s["lastAccessAt"] == nil {
		t.Errorf("%v", s)
	}
	a.expect(204, "", a.call("POST", "/share-sessions/logout", nil))
	a.expect(401, "SHARE_UNAUTHENTICATED", a.call("GET", "/accounting-package", nil))

	actions := []string{}
	for _, x := range c.expect(200, "", c.in(ws, "GET", "/shares/"+share["id"].(string)+"/accesses", nil)).items() {
		actions = append(actions, x.(m)["action"].(string))
	}
	if want := []string{"logged_out", "package_downloaded", "file_downloaded", "document_viewed", "access_granted", "code_requested", "link_opened"}; !slices.Equal(actions, want) {
		t.Errorf("%v", actions)
	}
}

func TestShareCodeAttempts(t *testing.T) {
	e := setup(t)
	c := e.verified()
	ws := c.workspace()
	_, _, token := c.shared(ws, nil)
	a := e.open(token)
	verify := func(code string) response { return a.call("POST", "/share-otp/verify", m{"code": code}) }
	a.expect(422, "CODE_EXPIRED", verify("000000")) // nenhum código pedido
	a.expect(202, "", a.call("POST", "/share-otp", nil))
	code := e.lastCode()
	wrong := fmt.Sprintf("%06d", (int(code[5]-'0')+1)%10)
	if wrong == code {
		wrong = "999999"
	}
	for range 5 {
		a.expect(422, "INVALID_CODE", verify(wrong))
	}
	a.expect(422, "CODE_EXPIRED", verify(code)) // esgotado, mesmo correto

	resend := func() string {
		e.exec(`UPDATE share_links SET otp_requested_at = now() - interval '61 seconds'`)
		a.expect(202, "", a.call("POST", "/share-otp", nil))
		return e.lastCode()
	}
	old := resend()
	fresh := resend()
	if old != fresh {
		a.expect(422, "INVALID_CODE", verify(old))
	}
	e.exec(`UPDATE share_otps SET expires_at = now()`)
	a.expect(422, "CODE_EXPIRED", verify(fresh))

	// Erros demais bloqueiam o link de vez.
	fresh = resend()
	e.exec(`UPDATE share_links SET failed_attempts = 30`)
	a.expect(422, "SHARE_INVALID", verify(fresh))
	b := &accountant{client: e.client()}
	b.expect(422, "SHARE_INVALID", b.call("POST", "/share-sessions", m{"token": token}))
	if s := c.shares(ws)[0].(m); s["status"] != "blocked" {
		t.Errorf("%v", s)
	}
}

func TestSimultaneousCodeAttempts(t *testing.T) {
	e := setup(t)
	c := e.verified()
	_, _, token := c.shared(c.workspace(), nil)
	a, b := e.open(token), e.open(token)
	a.expect(202, "", a.call("POST", "/share-otp", nil))
	code := e.lastCode()
	statuses := make([]int, 10)
	var wg sync.WaitGroup
	for i := range statuses {
		who := []*accountant{a, b}[i%2]
		cookie := who.cookie
		wg.Go(func() {
			statuses[i] = who.do("POST", "/public/share-otp/verify", m{"code": code}, "Cookie", cookie).status
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != 204 || statuses[1] == 204 || e.count(`SELECT access_count FROM share_links`) != 1 {
		t.Errorf("o código só pode ser usado uma vez: %v", statuses)
	}
}

func TestShareRevocationExpirationAndLimit(t *testing.T) {
	e := setup(t)
	c := e.verified()
	ws := c.workspace()
	pkg, share, token := c.shared(ws, m{"maxAccesses": 2, "expiresInDays": 1})
	revoke := "/shares/" + share["id"].(string) + "/revoke"
	a, b := e.enter(token), e.enter(token)
	again := &accountant{client: e.client()}
	again.expect(422, "SHARE_LIMIT_REACHED", again.call("POST", "/share-sessions", m{"token": token}))
	if s := c.shares(ws)[0].(m); s["status"] != "exhausted" {
		t.Errorf("%v", s)
	}
	a.expect(200, "", a.call("GET", "/accounting-package", nil)) // quem já entrou continua

	e.exec(`UPDATE share_sessions SET idle_expires_at = now() WHERE id = (SELECT min(id) FROM share_sessions)`)
	expired := 0
	for _, x := range []*accountant{a, b} {
		if x.call("GET", "/accounting-package", nil).code() == "SHARE_UNAUTHENTICATED" {
			expired++
		}
	}
	if expired != 1 {
		t.Errorf("%d sessões vencidas por inatividade", expired)
	}
	if r := c.expect(200, "", c.in(ws, "POST", revoke, nil)); r.str("status") != "revoked" || r.body["revokedAt"] == nil {
		t.Errorf("%v", r.body)
	}
	c.expect(200, "", c.in(ws, "POST", revoke, nil))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'share.revoked'`); n != 1 {
		t.Errorf("%d revogações auditadas", n)
	}
	for _, x := range []*accountant{a, b} {
		x.expect(401, "SHARE_UNAUTHENTICATED", x.call("GET", "/accounting-package/download", nil))
	}
	again.expect(422, "SHARE_INVALID", again.call("POST", "/share-sessions", m{"token": token}))
	again.expect(422, "SHARE_INVALID", again.call("POST", "/share-sessions", m{"token": "x"}))

	r := c.expect(201, "", c.in(ws, "POST", "/accounting/packages/"+pkg["id"].(string)+"/shares", m{"recipientEmail": accountantEmail}))
	_, token, _ = strings.Cut(r.str("url"), "#token=")
	x := e.enter(token)
	// Pedido feito antes da expiração não envia código depois dela.
	y := e.open(token)
	e.exec(`UPDATE share_links SET otp_requested_at = NULL`)
	y.expect(202, "", y.call("POST", "/share-otp", nil))
	e.exec(`UPDATE share_links SET expires_at = now()`)
	before := len(e.mail.sent[accountantEmail])
	e.runJobs()
	if len(e.mail.sent[accountantEmail]) != before {
		t.Error("código enviado para link vencido")
	}
	x.expect(401, "SHARE_UNAUTHENTICATED", x.call("GET", "/accounting-package", nil))
	if s := c.shares(ws)[0].(m); s["status"] != "expired" {
		t.Errorf("%v", s)
	}
}

func TestSharePermissions(t *testing.T) {
	e := setup(t)
	a, b, member, fresh := e.verified(), e.verified(), e.verified(), e.register()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": member.email, "role": "member"}))
	pkg, share, token := a.shared(ws, nil)
	create, id := "/accounting/packages/"+pkg["id"].(string)+"/shares", share["id"].(string)
	in := m{"recipientEmail": accountantEmail}

	member.expect(403, "FORBIDDEN", member.in(ws, "POST", create, in))
	member.expect(403, "FORBIDDEN", member.in(ws, "GET", "/shares", nil))
	member.expect(403, "FORBIDDEN", member.in(ws, "POST", "/shares/"+id+"/revoke", nil))
	for _, target := range []string{ws, b.workspace()} {
		b.expect(404, "NOT_FOUND", b.in(target, "POST", create, in))
		b.expect(404, "NOT_FOUND", b.in(target, "POST", "/shares/"+id+"/revoke", nil))
		b.expect(404, "NOT_FOUND", b.in(target, "GET", "/shares/"+id+"/accesses", nil))
	}
	if len(b.shares(b.workspace())) != 0 {
		t.Error("compartilhamento de outro workspace listado")
	}
	fresh.expect(403, "EMAIL_NOT_VERIFIED", fresh.in(fresh.workspace(), "POST", create, in))
	for _, bad := range []m{{}, {"recipientEmail": "x"}, {"recipientEmail": accountantEmail, "expiresInDays": 91}, {"recipientEmail": accountantEmail, "expiresInDays": 0}, {"recipientEmail": accountantEmail, "maxAccesses": 101}} {
		a.expect(400, "VALIDATION_FAILED", a.in(ws, "POST", create, bad))
	}

	// Dois contadores, dois workspaces: cada sessão só alcança o próprio pacote.
	_, _, otherToken := b.shared(b.workspace(), nil)
	x, y := e.enter(token), e.enter(otherToken)
	docID := x.expect(200, "", x.call("GET", "/accounting-package/documents", nil)).items()[0].(m)["id"].(string)
	fileID := x.expect(200, "", x.call("GET", "/accounting-package/files", nil)).items()[0].(m)["id"].(string)
	y.expect(404, "NOT_FOUND", y.call("GET", "/accounting-package/documents/"+docID, nil))
	y.expect(404, "NOT_FOUND", y.call("GET", "/accounting-package/files/"+fileID, nil))
	x.expect(403, "CROSS_ORIGIN_BLOCKED", x.do("POST", "/public/share-sessions/logout", nil, "Cookie", x.cookie, "Sec-Fetch-Site", "cross-site"))
}

func TestShareLinkShownAgain(t *testing.T) {
	e := setup(t)
	a, admin, member, b := e.verified(), e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": admin.email, "role": "admin"}))
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": member.email, "role": "member"}))
	_, share, token := a.shared(ws, nil)
	path := "/shares/" + share["id"].(string) + "/link"
	if share["hasLink"] != true {
		t.Errorf("%v", share)
	}
	if n := e.count(`SELECT count(*) FROM share_links WHERE position(convert_to($1, 'UTF8') IN token_sealed) > 0`, token); n != 0 {
		t.Error("segredo gravado em claro")
	}

	// Quem compartilha vê o link criado por outra pessoa, e ele abre o portal.
	r := admin.expect(200, "", admin.in(ws, "POST", path, nil))
	if r.str("url") != "https://notax.test/contador#token="+token {
		t.Errorf("link diferente do criado")
	}
	e.open(token)
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'share.link_viewed' AND metadata::text NOT LIKE '%' || $1 || '%'`, token); n != 1 {
		t.Errorf("%d consultas auditadas", n)
	}
	member.expect(403, "FORBIDDEN", member.in(ws, "POST", path, nil))
	b.expect(404, "NOT_FOUND", b.in(ws, "POST", path, nil))
	b.expect(404, "NOT_FOUND", b.in(b.workspace(), "POST", path, nil))

	e.exec(`UPDATE share_links SET token_sealed = '\x00'`) // APP_SECRET trocado
	a.expect(422, "SHARE_LINK_UNAVAILABLE", a.in(ws, "POST", path, nil))
	e.exec(`UPDATE share_links SET token_sealed = NULL`) // criado antes deste recurso
	a.expect(422, "SHARE_LINK_UNAVAILABLE", a.in(ws, "POST", path, nil))
	if s := a.shares(ws)[0].(m); s["hasLink"] != false || s["status"] != "active" {
		t.Errorf("%v", s)
	}
	e.exec(`UPDATE share_links SET token_sealed = '\x00'`)
	a.expect(200, "", a.in(ws, "POST", "/shares/"+share["id"].(string)+"/revoke", nil))
	a.expect(422, "SHARE_NOT_ACTIVE", a.in(ws, "POST", path, nil))
	if n := e.count(`SELECT count(*) FROM share_links WHERE token_sealed IS NOT NULL`); n != 0 {
		t.Error("o segredo deve sair do banco na revogação")
	}
}

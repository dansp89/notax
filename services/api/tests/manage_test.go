package tests

import (
	"strings"
	"testing"
)

func TestDevelopManagesUser(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	a, b := e.verified(), e.register()
	find := func(query string) []any {
		return dev.expect(200, "", dev.do("GET", "/platform/users?"+query, nil)).items()
	}
	id := find("q=" + a.email)[0].(m)["id"].(string)
	path := "/platform/users/" + id
	r := dev.expect(200, "", dev.do("GET", path, nil))
	ms := r.body["memberships"].([]any)
	if r.str("email") != a.email || len(ms) != 1 || ms[0].(m)["workspaceId"] != a.workspace() || ms[0].(m)["role"] != "owner" {
		t.Errorf("%v", r.body)
	}
	dev.expect(404, "NOT_FOUND", dev.do("GET", "/platform/users/01K00000000000000000000R01", nil))

	if l := find("status=pending"); len(l) != 1 || l[0].(m)["email"] != b.email {
		t.Errorf("%v", l)
	}
	if l := find("status=active"); len(l) != 2 {
		t.Errorf("%v", l)
	}
	if l := find("status=suspended"); len(l) != 0 {
		t.Errorf("%v", l)
	}
	dev.expect(400, "VALIDATION_FAILED", dev.do("GET", "/platform/users?status=x", nil))

	// Uma conta comum não alcança nenhuma destas rotas.
	next := newEmail()
	for _, x := range []struct {
		method, path string
		body         any
	}{{"GET", path, nil}, {"PATCH", path, m{"name": "X", "email": next}}, {"POST", path + "/password", m{"password": password}}} {
		b.expect(403, "FORBIDDEN", b.do(x.method, x.path, x.body))
	}

	dev.expect(409, "EMAIL_ALREADY_REGISTERED", dev.do("PATCH", path, m{"name": "Ana", "email": b.email}))
	fieldError(t, dev.do("PATCH", path, m{"name": "", "email": next}), "name")
	old := a.email
	if r := dev.expect(200, "", dev.do("PATCH", path, m{"name": "Ana Corrigida", "email": next})); r.str("name") != "Ana Corrigida" || r.str("email") != next {
		t.Errorf("%v", r.body)
	}
	e.runJobs()
	if msgs := e.mail.sent[old]; !strings.Contains(msgs[len(msgs)-1], "outro endereço") {
		t.Errorf("endereço antigo não avisado: %q", msgs)
	}
	a.expect(401, "UNAUTHENTICATED", a.do("GET", "/auth/me", nil)) // o e-mail mudou: é preciso entrar de novo
	a = a.login(next, password)

	fieldError(t, dev.do("POST", path+"/password", m{"password": "curta"}), "password")
	dev.expect(200, "", dev.do("POST", path+"/password", m{"password": "senha-definida-1"}))
	a.expect(401, "UNAUTHENTICATED", a.do("GET", "/auth/me", nil))
	e.client().login(next, "senha-definida-1")

	self := "/platform/users/" + find("q=develop@")[0].(m)["id"].(string)
	dev.expect(403, "DEVELOP_PROTECTED", dev.do("PATCH", self, m{"name": "X", "email": next}))
	dev.expect(403, "DEVELOP_PROTECTED", dev.do("POST", self+"/password", m{"password": "senha-definida-1"}))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action IN ('user.updated', 'user.password_set')`); n != 2 {
		t.Errorf("%d registros", n)
	}
}

func TestWorkspaceCounts(t *testing.T) {
	e := setup(t)
	a, b := e.verified(), e.verified()
	ws := a.workspace()
	a.expect(200, "", a.upload(ws, nfceXML(key("13", 1, "1"), 1, true)))
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": b.email, "role": "member"}))
	check := func(w m) {
		t.Helper()
		if w["memberCount"] != 2.0 || w["documentCount"] != 1.0 {
			t.Errorf("%v", w)
		}
	}
	check(a.expect(200, "", a.do("GET", "/workspaces", nil)).items()[0].(m))
	check(a.expect(200, "", a.do("GET", "/workspaces/"+ws, nil)).body)
	check(a.expect(200, "", a.do("PATCH", "/workspaces/"+ws, m{"name": "Loja"})).body)
	if w := a.expect(201, "", a.do("POST", "/workspaces", m{"name": "Outro"})).body; w["memberCount"] != 1.0 || w["documentCount"] != 0.0 {
		t.Errorf("%v", w)
	}
}

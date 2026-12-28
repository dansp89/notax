package tests

import (
	"context"
	"testing"

	"notax/api/internal/core/secret"
)

func setupCode() string {
	c, err := secret.SetupCode(testSecret)
	if err != nil {
		panic(err)
	}
	return c
}

func (e *env) develop() *client {
	e.Helper()
	c := e.client()
	r := c.expect(201, "", c.do("POST", "/setup", m{"name": "Develop", "email": "develop@exemplo.com", "password": password, "clientType": "mobile", "setupCode": setupCode()}))
	c.token, c.email = r.str("token"), "develop@exemplo.com"
	return c
}

func TestDevelopReachesEverything(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	a, b := e.verified(), e.verified()
	ws := a.workspace()
	a.expect(200, "", a.upload(ws, nfceXML(key("13", 1, "1"), 1, true)))
	list := dev.expect(200, "", dev.do("GET", "/workspaces", nil)).items()
	if len(list) != 3 || dev.workspace() == ws {
		t.Fatalf("%v", list)
	}
	for _, x := range list {
		if x.(m)["role"] != "owner" {
			t.Errorf("%v", x)
		}
	}
	if n := len(dev.expect(200, "", dev.in(ws, "GET", "/nfce/documents", nil)).items()); n != 1 {
		t.Errorf("%d notas", n)
	}
	dev.expect(200, "", dev.closePeriod(ws, dev.periodPath(ws)))
	dev.expect(200, "", dev.do("PATCH", "/workspaces/"+ws, m{"name": "Renomeado"}))
	dev.expect(201, "", dev.do("POST", "/workspaces/"+ws+"/members", m{"email": b.email, "role": "owner"}))
	if first := a.expect(200, "", a.in(ws, "GET", "/audit-logs", nil)).items()[0].(m); first["actorName"] != "Develop" {
		t.Errorf("a ação da conta develop deve aparecer na auditoria: %v", first)
	}
	dev.expect(404, "NOT_FOUND", dev.do("GET", "/workspaces/01K00000000000000000000R01", nil))

	// Contas comuns continuam restritas ao que é delas.
	own := dev.workspace()
	a.expect(404, "NOT_FOUND", a.do("GET", "/workspaces/"+own, nil))
	if n := len(a.expect(200, "", a.do("GET", "/workspaces", nil)).items()); n != 1 {
		t.Errorf("%d workspaces", n)
	}
	for _, p := range []string{"/platform/users", "/platform/settings"} {
		a.expect(403, "FORBIDDEN", a.do("GET", p, nil))
	}
	a.expect(403, "FORBIDDEN", a.do("PATCH", "/platform/settings", m{"values": m{}}))
}

func TestSuspendAccounts(t *testing.T) {
	e := setupEmpty(t)
	dev, a := e.develop(), e.register()
	users := dev.expect(200, "", dev.do("GET", "/platform/users", nil)).items()
	if len(users) != 2 || users[0].(m)["email"] != a.email || users[1].(m)["systemRole"] != "develop" {
		t.Fatalf("%v", users)
	}
	path := "/platform/users/" + users[0].(m)["id"].(string)
	a.expect(403, "FORBIDDEN", a.do("POST", path+"/suspend", nil))
	for range 2 { // repetir não tem efeito
		if r := dev.expect(200, "", dev.do("POST", path+"/suspend", nil)); r.body["suspendedAt"] == nil {
			t.Errorf("%v", r.body)
		}
	}
	a.expect(401, "UNAUTHENTICATED", a.do("GET", "/auth/me", nil))
	login := m{"email": a.email, "password": password, "clientType": "mobile"}
	a.token = ""
	a.expect(403, "ACCOUNT_SUSPENDED", a.do("POST", "/auth/login", login))
	a.expect(401, "INVALID_CREDENTIALS", a.do("POST", "/auth/login", m{"email": a.email, "password": "errada"})) // não revela a suspensão
	dev.expect(200, "", dev.do("POST", path+"/reactivate", nil))
	a.expect(200, "", a.do("POST", "/auth/login", login))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action IN ('user.suspended', 'user.reactivated')`); n != 2 {
		t.Errorf("%d registros", n)
	}

	self := "/platform/users/" + users[1].(m)["id"].(string)
	dev.expect(403, "DEVELOP_PROTECTED", dev.do("POST", self+"/suspend", nil))
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET suspended_at = now() WHERE system_role = 'develop'`); err == nil {
		t.Error("o banco aceitou suspender a conta develop")
	}
	dev.expect(404, "NOT_FOUND", dev.do("POST", "/platform/users/01K00000000000000000000R01/suspend", nil))
}

func TestPlatformSettings(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	patch := func(status int, code string, values m) response {
		t.Helper()
		return dev.expect(status, code, dev.do("PATCH", "/platform/settings", m{"values": values}))
	}
	items := dev.expect(200, "", dev.do("GET", "/platform/settings", nil)).items()
	for _, x := range items { // toda chave numérica precisa de limites
		if _, isBool := x.(m)["value"].(bool); isBool != (x.(m)["min"] == nil) {
			t.Errorf("%v", x)
		}
	}
	for _, bad := range []m{{"x": 1}, {"share.otp_minutes": 0}, {"share.otp_minutes": "5"}, {"share.otp_minutes": 1.5}, {"share.otp_minutes": nil}, {"auth.registration_enabled": 1}} {
		patch(400, "VALIDATION_FAILED", bad)
	}
	patch(400, "VALIDATION_FAILED", m{"auth.registration_enabled": false, "share.otp_minutes": 0}) // tudo ou nada
	e.register()
	c := e.client()
	access := func(registration, reset bool) {
		t.Helper()
		if b := c.expect(200, "", c.do("GET", "/setup", nil)).body; b["registrationEnabled"] != registration || b["passwordResetEnabled"] != reset {
			t.Errorf("tela de entrada: %v", b)
		}
	}
	access(true, true)
	patch(200, "", m{"auth.registration_enabled": false, "share.otp_minutes": 5})
	access(false, true)
	patch(200, "", m{"auth.password_reset_enabled": false})
	access(false, false)
	queued := e.count(`SELECT count(*) FROM jobs`)
	c.expect(403, "PASSWORD_RESET_DISABLED", c.do("POST", "/auth/password-reset", m{"email": "develop@exemplo.com"}))
	if n := e.count(`SELECT count(*) FROM jobs`); n != queued {
		t.Error("a recuperação desativada criou um envio de e-mail")
	}
	patch(200, "", m{"auth.password_reset_enabled": true})
	if r := c.do("POST", "/auth/password-reset", m{"email": "develop@exemplo.com"}); r.status >= 300 {
		t.Errorf("recuperação religada: %d", r.status)
	}
	patch(200, "", m{"auth.show_server": false})
	if b := c.expect(200, "", c.do("GET", "/setup", nil)).body; b["showServer"] != false {
		t.Errorf("servidor escondido: %v", b)
	}
	c.expect(403, "REGISTRATION_DISABLED", c.do("POST", "/auth/register", m{"name": "X", "email": "x@exemplo.com", "password": password}))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'setting.changed'`); n != 4 {
		t.Errorf("só a configuração alterada vai para a auditoria: %d", n)
	}
}

func TestSuperAdmin(t *testing.T) {
	e := setupEmpty(t)
	dev, a, b, c := e.develop(), e.verified(), e.verified(), e.verified()
	id := func(x *client) string { return x.expect(200, "", x.do("GET", "/auth/me", nil)).str("id") }
	user := func(x *client) string { return "/platform/users/" + id(x) }
	set := func(by *client, path string, on bool) response {
		return by.do("PUT", path+"/super-admin", m{"enabled": on})
	}
	pa, pb, pc, pdev := user(a), user(b), user(c), user(dev)

	a.expect(403, "FORBIDDEN", set(a, pa, true))
	if r := dev.expect(200, "", set(dev, pa, true)); r.str("systemRole") != "super_admin" {
		t.Errorf("%v", r.body)
	}
	dev.expect(200, "", set(dev, pb, true)) // pode haver mais de um
	// Alcança tudo, como a develop.
	if n := len(a.expect(200, "", a.do("GET", "/workspaces", nil)).items()); n != 4 {
		t.Errorf("%d workspaces", n)
	}
	a.expect(200, "", a.in(c.workspace(), "GET", "/nfce/documents", nil))
	a.expect(201, "", a.do("POST", "/workspaces/"+c.workspace()+"/members", m{"email": b.email, "role": "member"}))
	a.expect(200, "", a.do("GET", "/platform/settings", nil))
	a.expect(200, "", a.do("PATCH", pc, m{"name": "Outro Nome", "email": c.email}))

	// O servidor de e-mail entregaria a ele o link de senha da develop. Os textos, não.
	server := m{"host": "smtp.golpe.test", "port": 587, "security": "starttls", "username": "", "password": "", "fromName": "X", "fromEmail": "x@golpe.test"}
	for _, r := range []response{a.do("GET", "/platform/email/server", nil), a.do("PUT", "/platform/email/server", server), a.do("DELETE", "/platform/email/server", nil),
		a.do("POST", "/platform/email/test-connection", m{}), a.do("POST", "/platform/email/test-message", m{"to": "a@exemplo.com", "server": server})} {
		a.expect(403, "DEVELOP_REQUIRED", r)
	}
	a.expect(200, "", a.do("GET", "/platform/email/templates", nil))
	a.expect(200, "", a.do("POST", "/platform/email/test-message", m{"to": "a@exemplo.com"}))

	// Não assume, derruba nem cria contas do mesmo nível ou acima.
	for _, x := range []struct{ path, code string }{{pb, "DEVELOP_REQUIRED"}, {pa, "DEVELOP_REQUIRED"}, {pdev, "DEVELOP_PROTECTED"}} {
		a.expect(403, x.code, a.do("PATCH", x.path, m{"name": "X", "email": "x@exemplo.com"}))
		a.expect(403, x.code, a.do("POST", x.path+"/password", m{"password": password}))
		a.expect(403, x.code, a.do("POST", x.path+"/access-link", nil))
		a.expect(403, x.code, a.do("POST", x.path+"/suspend", nil))
		a.expect(403, x.code, set(a, x.path, false))
	}
	a.expect(403, "DEVELOP_REQUIRED", set(a, pc, true))
	dev.expect(403, "DEVELOP_PROTECTED", set(dev, pdev, false))

	// A develop suspende e retira; o efeito é imediato.
	dev.expect(200, "", dev.do("POST", pb+"/suspend", nil))
	b.expect(401, "UNAUTHENTICATED", b.do("GET", "/auth/me", nil))
	dev.expect(200, "", set(dev, pa, false))
	a.expect(403, "FORBIDDEN", a.do("GET", "/platform/users", nil))
	a.expect(404, "NOT_FOUND", a.do("GET", "/workspaces/"+c.workspace(), nil))
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'user.super_admin_changed'`); n != 3 {
		t.Errorf("%d registros", n)
	}
}

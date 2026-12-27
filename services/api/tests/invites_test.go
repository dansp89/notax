package tests

import (
	"context"
	"strings"
	"testing"

	"notax/api/internal/core/identity"
)

func newEmail() string { return strings.ToLower(identity.New().String()) + "@exemplo.com" }

func TestInvite(t *testing.T) {
	e := setup(t)
	owner, admin, viewer, stranger := e.verified(), e.verified(), e.verified(), e.verified()
	ws := "/workspaces/" + owner.workspace()
	owner.expect(201, "", owner.do("POST", ws+"/members", m{"email": admin.email, "role": "admin"}))
	owner.expect(201, "", owner.do("POST", ws+"/members", m{"email": viewer.email, "role": "viewer"}))
	// Convites funcionam com o cadastro público desligado.
	if _, err := e.pool.Exec(context.Background(), `UPDATE system_settings SET value = 'false' WHERE key = 'auth.registration_enabled'`); err != nil {
		t.Fatal(err)
	}
	invite := func(c *client, email, role string) response {
		return c.do("POST", ws+"/invites", m{"email": email, "role": role})
	}
	guest := e.client()
	guest.email = newEmail()
	viewer.expect(403, "FORBIDDEN", invite(viewer, guest.email, "member"))
	stranger.expect(404, "NOT_FOUND", invite(stranger, guest.email, "member"))
	stranger.expect(404, "NOT_FOUND", stranger.do("GET", ws+"/invites", nil))
	admin.expect(403, "FORBIDDEN", invite(admin, guest.email, "member"))
	owner.expect(400, "VALIDATION_FAILED", invite(owner, guest.email, "root"))
	owner.expect(409, "ALREADY_MEMBER", invite(owner, viewer.email, "member"))

	owner.expect(201, "", invite(owner, guest.email, "viewer"))
	e.runJobs()
	old := guest.mailedToken("convite")
	id := owner.expect(201, "", invite(owner, guest.email, "member")).str("id")
	e.runJobs()
	token := guest.mailedToken("convite")
	open := func(token string) response { return guest.do("POST", "/invites/open", m{"token": token}) }
	guest.expect(422, "INVALID_INVITE", open(old))
	if r := guest.expect(200, "", open(token)); r.str("email") != guest.email || r.str("role") != "member" || r.body["hasAccount"] != false {
		t.Errorf("%v", r.body)
	}
	admin.expect(403, "FORBIDDEN", admin.do("GET", ws+"/invites", nil))
	if items := owner.expect(200, "", owner.do("GET", ws+"/invites", nil)).items(); len(items) != 1 || items[0].(m)["id"] != id || items[0].(m)["expiresAt"] == nil {
		t.Errorf("%v", items)
	}
	accept := func(token string) response {
		return guest.do("POST", "/invites/accept", m{"token": token, "name": "Convidada", "password": password, "clientType": "mobile"})
	}
	fieldError(t, guest.do("POST", "/invites/accept", m{"token": token, "name": "Convidada", "password": "curta"}), "password")
	guest.token = guest.expect(201, "", accept(token)).str("token")
	guest.expect(422, "INVALID_INVITE", accept(token))
	if me := guest.do("GET", "/auth/me", nil); me.str("email") != guest.email || me.body["emailVerified"] != true {
		t.Errorf("%v", me.body)
	}
	if list := guest.expect(200, "", guest.do("GET", "/workspaces", nil)).items(); len(list) != 1 || list[0].(m)["role"] != "member" {
		t.Errorf("%v", list)
	}

	// Cancelado, expirado ou feito por quem perdeu a permissão: não vale mais.
	sent := func(by *client) (string, string) {
		g := e.client()
		g.email = newEmail()
		id := by.expect(201, "", invite(by, g.email, "member")).str("id")
		e.runJobs()
		return id, g.mailedToken("convite")
	}
	id, token = sent(owner)
	stranger.expect(404, "NOT_FOUND", stranger.do("DELETE", ws+"/invites/"+id, nil))
	admin.expect(403, "FORBIDDEN", admin.do("DELETE", ws+"/invites/"+id, nil))
	owner.expect(204, "", owner.do("DELETE", ws+"/invites/"+id, nil))
	guest.expect(422, "INVALID_INVITE", accept(token))
	id, token = sent(owner)
	if _, err := e.pool.Exec(context.Background(), `UPDATE workspace_invites SET expires_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	guest.expect(422, "INVALID_INVITE", accept(token))
	var member string
	for _, x := range owner.do("GET", ws+"/members", nil).body["items"].([]any) {
		if x.(m)["email"] == admin.email {
			member = ws + "/members/" + x.(m)["id"].(string)
		}
	}
	owner.expect(200, "", owner.do("PATCH", member, m{"role": "owner"}))
	_, token = sent(admin)
	owner.expect(200, "", owner.do("PATCH", member, m{"role": "admin"}))
	guest.expect(422, "INVALID_INVITE", open(token))
	guest.expect(422, "INVALID_INVITE", accept(token))
}

func TestInviteTakesOverUnverifiedAccount(t *testing.T) {
	e := setup(t)
	owner, squatter := e.verified(), e.register()
	ws := owner.workspace()
	invite := m{"email": squatter.email, "role": "member"}
	owner.expect(201, "", owner.do("POST", "/workspaces/"+ws+"/invites", invite))
	e.runJobs()
	guest := e.client()
	guest.token = guest.expect(201, "", guest.do("POST", "/invites/accept", m{"token": squatter.mailedToken("convite"), "name": "Dona do e-mail", "password": "senha-da-dona-1", "clientType": "mobile"})).str("token")
	guest.expect(200, "", guest.do("GET", "/workspaces/"+ws, nil))
	squatter.expect(401, "UNAUTHENTICATED", squatter.do("GET", "/auth/me", nil))
	anon := e.client()
	anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": squatter.email, "password": password}))
}

func TestInviteForAccountConfirmedLater(t *testing.T) {
	e := setup(t)
	owner, late := e.verified(), e.register()
	ws := owner.workspace()
	owner.expect(201, "", owner.do("POST", "/workspaces/"+ws+"/invites", m{"email": late.email, "role": "viewer"}))
	e.runJobs()
	late.expect(204, "", late.do("POST", "/auth/email-verification/confirm", m{"token": late.mailedToken("confirmar-email")}))
	token := late.mailedToken("convite")
	if r := late.expect(200, "", late.do("POST", "/invites/open", m{"token": token})); r.body["hasAccount"] != true {
		t.Errorf("%v", r.body)
	}
	late.expect(204, "", late.do("POST", "/invites/accept", m{"token": token}))
	late.expect(200, "", late.do("GET", "/workspaces/"+ws, nil))
	late.login(late.email, password)
}

func TestDevelopCreatesUsers(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	a := e.verified()
	ws := a.workspace()
	create := func(c *client, in m) response { return c.do("POST", "/platform/users", in) }
	ana, bia := newEmail(), newEmail()
	a.expect(403, "FORBIDDEN", create(a, m{"name": "Ana", "email": ana, "password": password}))
	fieldError(t, create(dev, m{"name": "", "email": ana}), "name")
	fieldError(t, create(dev, m{"name": "Ana", "email": ana, "password": "curta"}), "password")
	fieldError(t, create(dev, m{"name": "Ana", "email": ana, "workspaceId": ws, "role": "root"}), "role")
	fieldError(t, create(dev, m{"name": "Ana", "email": ana, "workspaceId": "nada", "role": "member"}), "workspaceId")
	dev.expect(409, "EMAIL_ALREADY_REGISTERED", create(dev, m{"name": "Ana", "email": a.email}))

	// Com senha: a pessoa entra na hora, no workspace escolhido.
	if r := dev.expect(200, "", create(dev, m{"name": "Ana Lima", "email": ana, "password": password, "workspaceId": ws, "role": "member"})); r.body["workspaceCount"] != 1.0 || r.body["emailVerified"] != true {
		t.Errorf("%v", r.body)
	}
	c := e.client().login(ana, password)
	if list := c.do("GET", "/workspaces", nil).items(); len(list) != 1 || list[0].(m)["id"] != ws || list[0].(m)["role"] != "member" {
		t.Errorf("%v", list)
	}

	// Sem senha: a pessoa cria a dela pelo link e tem workspace próprio.
	b := e.client()
	b.email = bia
	id := dev.expect(200, "", create(dev, m{"name": "Bia", "email": bia})).str("id")
	e.runJobs()
	first := b.mailedToken("redefinir-senha")
	dev.expect(200, "", dev.do("POST", "/platform/users/"+id+"/access-link", nil))
	e.runJobs()
	reset := func(token string) response {
		return b.do("POST", "/auth/password-reset/confirm", m{"token": token, "password": "senha-da-bia-1"})
	}
	b.expect(204, "", reset(b.mailedToken("redefinir-senha")))
	b.expect(422, "INVALID_TOKEN", reset(first))
	b = b.login(bia, "senha-da-bia-1")
	if list := b.do("GET", "/workspaces", nil).items(); len(list) != 1 || list[0].(m)["role"] != "owner" {
		t.Errorf("%v", list)
	}
	a.expect(403, "FORBIDDEN", a.do("POST", "/platform/users/"+id+"/access-link", nil))

	if list := dev.expect(200, "", dev.do("GET", "/platform/users?q=ANA%20li", nil)).items(); len(list) != 1 || list[0].(m)["email"] != ana {
		t.Errorf("%v", list)
	}
}

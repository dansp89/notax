package tests

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http/httptest"
	"strings"
	"testing"

	"notax/api/internal/app"
	"notax/api/internal/core/identity"
)

func (c *client) login(email, password string) *client {
	c.Helper()
	other := c.client()
	other.email = email
	other.token = other.expect(200, "", other.do("POST", "/auth/login", m{"email": email, "password": password, "clientType": "mobile"})).str("token")
	return other
}

func fieldError(t *testing.T, r response, field string) {
	t.Helper()
	e, _ := r.body["error"].(map[string]any)
	fields, _ := e["fields"].(map[string]any)
	if r.status != 400 || fields[field] == nil {
		t.Fatalf("esperado erro em %s: %d %v", field, r.status, r.body)
	}
}

func TestChangeName(t *testing.T) {
	e := setup(t)
	c := e.register()
	fieldError(t, c.do("PATCH", "/auth/me", m{"name": " "}), "name")
	if r := c.expect(200, "", c.do("PATCH", "/auth/me", m{"name": " Ana Lima "})); r.str("name") != "Ana Lima" {
		t.Errorf("%v", r.body)
	}
	if r := c.do("GET", "/auth/me", nil); r.str("name") != "Ana Lima" || r.str("email") != c.email {
		t.Errorf("%v", r.body)
	}
	anon := e.client()
	anon.expect(401, "UNAUTHENTICATED", anon.do("PATCH", "/auth/me", m{"name": "X"}))
}

func TestChangePassword(t *testing.T) {
	e := setup(t)
	c := e.register()
	other, stranger := c.login(c.email, password), e.register()
	anon := e.client()
	anon.expect(202, "", anon.do("POST", "/auth/password-reset", m{"email": c.email}))
	e.runJobs()

	change := func(current, next string) response {
		return c.do("POST", "/auth/me/password", m{"currentPassword": current, "password": next})
	}
	fieldError(t, change("errada-errada", "nova-senha-forte"), "currentPassword")
	fieldError(t, change("", "nova-senha-forte"), "currentPassword")
	fieldError(t, change(password, "curta"), "password")
	fieldError(t, change(password, password), "password")
	other.expect(200, "", other.do("GET", "/auth/me", nil))

	c.expect(204, "", change(password, "nova-senha-forte"))
	c.expect(200, "", c.do("GET", "/auth/me", nil))
	stranger.expect(200, "", stranger.do("GET", "/auth/me", nil))
	other.expect(401, "UNAUTHENTICATED", other.do("GET", "/auth/me", nil))
	anon.expect(401, "INVALID_CREDENTIALS", anon.do("POST", "/auth/login", m{"email": c.email, "password": password}))
	c.login(c.email, "nova-senha-forte")
	anon.expect(422, "INVALID_TOKEN", anon.do("POST", "/auth/password-reset/confirm", m{"token": c.mailedToken("redefinir-senha"), "password": "outra-senha-forte"}))
	e.runJobs()
	if msgs := e.mail.sent[c.email]; !strings.Contains(msgs[len(msgs)-1], "senha da sua conta foi alterada") {
		t.Errorf("aviso não enviado: %q", msgs)
	}

	for range 10 {
		change("errada-errada", "mais-uma-senha")
	}
	c.expect(429, "RATE_LIMITED", change("nova-senha-forte", "mais-uma-senha"))
}

func TestChangeEmail(t *testing.T) {
	e := setup(t)
	c, other := e.register(), e.register()
	e.runJobs()
	old := c.email
	next := strings.ToLower(identity.New().String()) + "@exemplo.com"
	ask := func(email, password string) response {
		return c.do("POST", "/auth/me/email", m{"email": email, "password": password})
	}
	fieldError(t, ask(next, "errada-errada"), "password")
	fieldError(t, ask(old, password), "email")
	c.expect(409, "EMAIL_ALREADY_REGISTERED", ask(other.email, password))
	c.expect(202, "", ask(" "+strings.ToUpper(next), password))
	e.runJobs()
	if r := c.do("GET", "/auth/me", nil); r.str("email") != old {
		t.Errorf("mudou antes da confirmação: %v", r.body)
	}

	c.email = next
	token, anon := c.mailedToken("confirmar-novo-email"), e.client()
	confirm := func(token string) response {
		return anon.do("POST", "/auth/email-change/confirm", m{"token": token})
	}
	anon.expect(422, "INVALID_TOKEN", anon.do("POST", "/auth/email-verification/confirm", m{"token": token}))
	anon.expect(422, "INVALID_TOKEN", confirm("falso"))
	anon.expect(204, "", confirm(token))
	anon.expect(422, "INVALID_TOKEN", confirm(token))
	// Confirmado fora da conta, encerra as sessões dela.
	c.expect(401, "UNAUTHENTICATED", c.do("GET", "/auth/me", nil))
	c = c.login(next, password)
	if r := c.do("GET", "/auth/me", nil); r.str("email") != next || r.body["emailVerified"] != true {
		t.Errorf("%v", r.body)
	}
	e.runJobs()
	if msgs := e.mail.sent[old]; !strings.Contains(msgs[len(msgs)-1], "outro endereço") {
		t.Errorf("endereço antigo não avisado: %q", msgs)
	}

	// O endereço foi registrado por outra pessoa enquanto o link estava aberto.
	contested := strings.ToLower(identity.New().String()) + "@exemplo.com"
	c.expect(202, "", ask(contested, password))
	e.runJobs()
	c.email = contested
	token = c.mailedToken("confirmar-novo-email")
	anon.expect(201, "", anon.do("POST", "/auth/register", m{"name": "Outra", "email": contested, "password": password, "clientType": "mobile"}))
	anon.expect(409, "EMAIL_ALREADY_REGISTERED", confirm(token))

	// Trocar a senha cancela a troca de e-mail pendente.
	last := strings.ToLower(identity.New().String()) + "@exemplo.com"
	c.expect(202, "", ask(last, password))
	e.runJobs()
	c.email = last
	c.expect(204, "", c.do("POST", "/auth/me/password", m{"currentPassword": password, "password": "nova-senha-forte"}))
	anon.expect(422, "INVALID_TOKEN", confirm(c.mailedToken("confirmar-novo-email")))

	// Inclusive a que ainda estava na fila de envio.
	queued := strings.ToLower(identity.New().String()) + "@exemplo.com"
	c.expect(202, "", ask(queued, "nova-senha-forte"))
	c.expect(204, "", c.do("POST", "/auth/me/password", m{"currentPassword": "nova-senha-forte", "password": "outra-senha-forte"}))
	e.runJobs()
	if n := len(e.mail.sent[queued]); n != 0 {
		t.Errorf("%d links enviados depois da troca de senha", n)
	}
}

func (c *client) avatar(method string, body []byte) *httptest.ResponseRecorder {
	return c.raw(method, "/auth/me/avatar", body)
}

func (c *client) raw(method, path string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://notax.test"+app.Prefix+path, bytes.NewReader(body))
	r.Header.Set("X-Forwarded-For", c.ip)
	r.Header.Set("Authorization", "Bearer "+c.token)
	w := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(w, r)
	return w
}

func TestAvatar(t *testing.T) {
	e := setup(t)
	c, other := e.register(), e.register()
	photo := func(side int) []byte {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, side, side)), nil); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	avatarID := func() any { return c.do("GET", "/auth/me", nil).body["avatarId"] }
	if avatarID() != nil || c.avatar("GET", nil).Code != 404 {
		t.Error("conta nova não tem foto")
	}
	for name, bad := range map[string][]byte{"texto": []byte("<svg onload=alert(1)>"), "vazia": nil, "enorme": photo(1025), "cortada": photo(64)[:200], "pesada": make([]byte, 2<<20+1)} {
		if w := c.avatar("PUT", bad); w.Code != 422 {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	// Metadados da foto original, como a localização, não podem ser guardados.
	raw := photo(64)
	secret := "GPS-secreto"
	raw = append(append(append([]byte{}, raw[:2]...), append([]byte{0xff, 0xe1, 0, byte(len(secret) + 2)}, secret...)...), raw[2:]...)
	if w := c.avatar("PUT", raw); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	first := avatarID()
	w := c.avatar("GET", nil)
	if first == nil || w.Code != 200 || w.Header().Get("Content-Type") != "image/jpeg" || bytes.Contains(w.Body.Bytes(), []byte(secret)) {
		t.Errorf("%v %d %v", first, w.Code, w.Header())
	}
	if other.avatar("GET", nil).Code != 404 {
		t.Error("foto visível em outra conta")
	}
	if w := c.avatar("PUT", photo(32)); w.Code != 200 || avatarID() == first {
		t.Error("a troca deveria mudar o identificador")
	}
	if n := e.count(`SELECT count(*) FROM user_avatars`); n != 1 {
		t.Errorf("%d fotos", n)
	}
	if c.avatar("DELETE", nil).Code != 204 || avatarID() != nil {
		t.Error("foto não removida")
	}
}

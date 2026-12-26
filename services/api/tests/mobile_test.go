package tests

import (
	"strings"
	"testing"
)

const appOrigin = "https://app.notax.localhost"

func TestMobileOrigin(t *testing.T) {
	e := setup(t)
	c := e.client()
	for _, origin := range []string{appOrigin, "capacitor://app.notax.localhost"} {
		r := c.do("OPTIONS", "/nfce/captures", nil, "Origin", origin, "Access-Control-Request-Method", "POST")
		if r.status != 204 || r.header.Get("Access-Control-Allow-Origin") != origin || !strings.Contains(r.header.Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
			t.Errorf("preflight de %s: %d %v", origin, r.status, r.header)
		}
		if r.header.Get("Access-Control-Allow-Credentials") != "" {
			t.Error("a origem do aplicativo não pode usar cookies")
		}
	}

	// O aplicativo cria a conta e entra sem cookie, só com o token.
	r := c.expect(201, "", c.do("POST", "/auth/register", m{"name": "Ana", "email": "ana@exemplo.com", "password": password, "clientType": "mobile"},
		"Origin", appOrigin, "Sec-Fetch-Site", "cross-site"))
	if r.header.Get("Set-Cookie") != "" || r.str("token") == "" {
		t.Fatal("o aplicativo deve receber o token, e não um cookie")
	}
	me := c.expect(200, "", c.do("GET", "/auth/me", nil, "Origin", appOrigin, "Authorization", "Bearer "+r.str("token")))
	if me.header.Get("Access-Control-Allow-Origin") != appOrigin {
		t.Error("resposta sem a origem do aplicativo")
	}
	// Erros também precisam ser legíveis para o aplicativo.
	if r := c.do("GET", "/auth/me", nil, "Origin", appOrigin); r.status != 401 || r.header.Get("Access-Control-Allow-Origin") != appOrigin {
		t.Errorf("erro ilegível: %d", r.status)
	}

	// Um cookie de navegador nunca vale vindo dessa origem.
	web := c.expect(200, "", c.do("POST", "/auth/login", m{"email": "ana@exemplo.com", "password": password}))
	pair, _, _ := strings.Cut(web.header.Get("Set-Cookie"), ";")
	c.expect(200, "", c.do("GET", "/auth/me", nil, "Cookie", pair))
	c.expect(401, "UNAUTHENTICATED", c.do("GET", "/auth/me", nil, "Cookie", pair, "Origin", appOrigin))

	for _, origin := range []string{"https://localhost", "http://app.notax.localhost", "https://app.notax.localhost.evil.test", "null"} {
		r := c.expect(403, "CROSS_ORIGIN_BLOCKED", c.do("POST", "/auth/login", m{"email": "ana@exemplo.com", "password": password}, "Origin", origin))
		if r.header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("origem %s autorizada", origin)
		}
	}
}

package tests

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Erros de senha vindos de muitos lugares não podem deixar o dono da conta de fora.
func TestAccountLimitSparesKnownNetwork(t *testing.T) {
	e := setup(t)
	c := e.register()
	login := func(from *client, pass string) response {
		return from.do("POST", "/auth/login", m{"email": c.email, "password": pass})
	}
	home := e.client()
	home.expect(200, "", login(home, password))
	if err := e.cache.Set(context.Background(), "rl:login-account:"+c.email, 1000, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	away := e.client()
	away.expect(429, "RATE_LIMITED", login(away, password))
	home.ip = strings.TrimSuffix(home.ip, "::1") + "::2" // outro endereço da mesma casa
	home.expect(200, "", login(home, password))
	// A rede conhecida continua com o próprio limite.
	for range 8 {
		home.expect(401, "INVALID_CREDENTIALS", login(home, "errada"))
	}
	home.expect(429, "RATE_LIMITED", login(home, password))
}

// Quem usa IPv6 dispõe de um /64 inteiro: trocar de endereço não zera os limites.
func TestLimitsGroupIPv6Network(t *testing.T) {
	e := setup(t)
	c := e.register()
	anon := e.client()
	network := strings.Join(strings.Split(anon.ip, ":")[:4], ":")
	for i := range 11 {
		anon.ip = network + ":" + strings.Repeat("a", i%4+1) + "::" + string(rune('1'+i%9))
		want, code := 401, "INVALID_CREDENTIALS"
		if i == 10 {
			want, code = 429, "RATE_LIMITED"
		}
		anon.expect(want, code, anon.do("POST", "/auth/login", m{"email": c.email, "password": "errada"}))
	}
}

func TestStorageQuota(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	upload := func(n int) response { return c.upload(ws, nfceXML(key("13", n, "1"), n, true)) }
	if r := upload(1).result(0); r["outcome"] != "created" {
		t.Fatalf("%v", r)
	}
	e.exec(`UPDATE fiscal_files SET size_bytes = 50::bigint * 1073741824`)
	c.expect(422, "STORAGE_FULL", upload(2))
	// Outro workspace da mesma conta não abre espaço.
	other := c.expect(201, "", c.do("POST", "/workspaces", m{"name": "Outro"})).str("id")
	c.expect(422, "STORAGE_FULL", c.upload(other, nfceXML(key("13", 2, "1"), 2, true)))
	c.expect(422, "STORAGE_FULL", c.closePeriod(ws, c.periodPath(ws)))
	e.exec(`UPDATE system_settings SET value = '51' WHERE key = 'storage.account_gb'`)
	if r := upload(2).result(0); r["outcome"] != "created" {
		t.Fatalf("%v", r)
	}
	// Quem administra a instalação não tem limite.
	e.exec(`UPDATE system_settings SET value = '1' WHERE key = 'storage.account_gb'`)
	e.exec(`UPDATE users SET system_role = 'super_admin' WHERE email = $1`, c.email)
	if r := upload(3).result(0); r["outcome"] != "created" {
		t.Fatalf("%v", r)
	}
}

func TestInviteHidesContactsInNames(t *testing.T) {
	e := setup(t)
	c := e.verified()
	invite := func(workspace string) string {
		c.expect(200, "", c.do("PATCH", "/workspaces/"+c.workspace(), m{"name": workspace}))
		to := newEmail()
		c.expect(201, "", c.do("POST", "/workspaces/"+c.workspace()+"/invites", m{"email": to, "role": "member"}))
		e.runJobs()
		return e.mail.sent[to][0]
	}
	for _, bad := range []string{"Acesse golpe.test", "https://golpe.test", "WWW GOLPE", "ligue (92) 99999-0000", "a@golpe.test", "premio24.com", "x.co", "pix.c0m", "golpe。test", "golpe\u200b.test", "9_2_9_9_9_9_9_0", "9 2 9 9 9 9 9", strings.Repeat("Prêmio ", 12)} {
		if text := invite(bad); strings.Contains(text, bad) || !strings.Contains(text, "sem nome") {
			t.Errorf("%q foi no convite: %s", bad, text)
		}
	}
	for _, good := range []string{"Mercado São José Ltda.", "Loja 24 Horas", "J. Silva & Filhos", "Comércio S/A 2026"} {
		if text := invite(good); !strings.Contains(text, good) {
			t.Errorf("%q sumiu do convite: %s", good, text)
		}
	}
}

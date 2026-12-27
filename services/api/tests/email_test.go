package tests

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestEmailServer(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	const path = "/platform/email/server"
	c := e.register()
	for _, p := range []string{path, "/platform/email/templates"} {
		c.expect(403, "FORBIDDEN", c.do("GET", p, nil))
	}
	c.expect(403, "FORBIDDEN", c.do("POST", "/platform/email/test-message", m{"to": "a@exemplo.com"}))
	if r := dev.expect(200, "", dev.do("GET", path, nil)); r.str("source") != "environment" {
		t.Errorf("%v", r.body)
	}
	server := func(change m) m {
		out := m{"host": "smtp.exemplo.com", "port": 587, "security": "starttls", "username": "ana", "password": "segredo-smtp", "fromName": "NotaX", "fromEmail": "notas@exemplo.com"}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	for _, bad := range []m{{"host": "https://smtp.exemplo.com"}, {"port": 0}, {"security": "ssl"}, {"security": "none"}, {"fromEmail": "x"}, {"fromName": "a\nb"}, {"password": ""}} {
		dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path, server(bad)))
	}
	r := dev.expect(200, "", dev.do("PUT", path, server(nil)))
	if r.str("source") != "custom" || r.body["passwordSet"] != true || r.body["password"] != nil {
		t.Errorf("%v", r.body)
	}
	var sealed []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT password FROM email_server`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte("segredo")) {
		t.Errorf("senha em claro: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'email.server_changed' AND metadata::text NOT LIKE '%segredo%'`); n != 1 {
		t.Errorf("auditoria: %d", n)
	}
	// Sem digitar a senha, a guardada só vale para o mesmo servidor.
	dev.expect(200, "", dev.do("PUT", path, server(m{"password": "", "fromName": "Contas"})))
	for _, other := range []m{{"host": "outro.exemplo.com"}, {"port": 2525}, {"username": "bia"}} {
		other["password"] = ""
		dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path, server(other)))
		dev.expect(400, "VALIDATION_FAILED", dev.do("POST", "/platform/email/test-connection", m{"server": server(other)}))
	}
	dev.expect(200, "", dev.do("POST", "/platform/email/test-connection", m{}))
	if s := e.mail.server; s.Host != "smtp.exemplo.com" || s.Password != "segredo-smtp" || s.From != `"Contas" <notas@exemplo.com>` {
		t.Error("o teste não usou a configuração salva")
	}
	// O teste usa o que está na tela, sem gravar.
	dev.expect(200, "", dev.do("POST", "/platform/email/test-message", m{"to": "a@exemplo.com", "server": server(m{"host": "novo.exemplo.com"})}))
	if e.mail.server.Host != "novo.exemplo.com" || len(e.mail.sent["a@exemplo.com"]) != 1 {
		t.Error("teste de envio")
	}
	if r := dev.do("GET", path, nil); r.str("host") != "smtp.exemplo.com" {
		t.Errorf("o teste alterou a configuração: %v", r.body)
	}
	e.runJobs() // confirmação de e-mail do cadastro
	if e.mail.server.Host != "smtp.exemplo.com" {
		t.Error("a fila não usou o servidor da tela")
	}
	e.mail.fail = true
	dev.expect(422, "EMAIL_FAILED", dev.do("POST", "/platform/email/test-connection", m{}))
	e.mail.fail = false
	if r := dev.expect(200, "", dev.do("DELETE", path, nil)); r.str("source") != "environment" {
		t.Errorf("%v", r.body)
	}
}

func TestEmailTemplates(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	const path = "/platform/email/templates"
	verification := func() m {
		for _, x := range dev.expect(200, "", dev.do("GET", path, nil)).items() {
			if x.(m)["key"] == "email_verification" {
				return x.(m)
			}
		}
		t.Fatal("modelo ausente")
		return nil
	}
	original := verification()
	dev.expect(404, "NOT_FOUND", dev.do("PUT", path+"/outro", m{"subject": "a", "body": "b"}))
	dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path+"/email_verification", m{"subject": "a", "body": "sem o endereço"}))
	// Colado a outro endereço, o link levaria a chave de acesso a outro site.
	dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path+"/email_verification", m{"subject": "a", "body": "https://golpe.test/?x={link}"}))
	r := dev.expect(200, "", dev.do("POST", path+"/email_verification/preview", m{"subject": "Rascunho", "body": "Ainda <sem> endereço"}))
	if r.str("subject") != "Rascunho" || !strings.Contains(r.str("html"), "Ainda &lt;sem&gt;") {
		t.Errorf("%v", r.body)
	}
	dev.expect(200, "", dev.do("PUT", path+"/email_verification", m{"subject": "Bem-vindo", "body": "Oi!\r\n\r\n{link}"}))
	if v := verification(); v["body"] != "Oi!\n\n{link}" || v["updatedAt"] == nil {
		t.Errorf("%v", v)
	}
	c := e.register()
	e.runJobs()
	if e.mail.last.Subject != "Bem-vindo" || !strings.HasPrefix(e.mail.last.Text, "Oi!") || !strings.Contains(e.mail.last.HTML, "#token=") {
		t.Errorf("%+v", e.mail.last)
	}
	c.expect(204, "", c.do("POST", "/auth/email-verification/confirm", m{"token": c.mailedToken("confirmar-email")}))
	dev.expect(200, "", dev.do("POST", "/platform/email/test-message", m{"to": "a@exemplo.com", "template": m{"key": "share_code", "subject": "Código", "body": "{codigo}"}}))
	if e.mail.last.Subject != "[Teste] Código" || e.mail.last.Text != "123456\n" {
		t.Errorf("%+v", e.mail.last)
	}
	// Gravar o texto padrão desfaz a alteração.
	dev.expect(200, "", dev.do("PUT", path+"/email_verification", original["default"].(m)))
	if v := verification(); v["updatedAt"] != nil || e.count(`SELECT count(*) FROM email_templates`) != 0 {
		t.Errorf("%v", v)
	}
}

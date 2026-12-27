package email

import (
	"strings"
	"testing"
)

func TestDefaultTemplates(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range definitions {
		c := Content{d.subject, d.body}
		if seen[d.key] || c != c.clean() {
			t.Errorf("%s: chave repetida ou texto com sobras", d.key)
		}
		seen[d.key] = true
		if err := d.validate(c); err != nil {
			t.Errorf("%s: %v", d.key, err)
		}
		m := d.render(c, d.samples("https://notax.test"))
		if strings.Contains(m.Text+m.Subject, "{") || strings.Contains(m.HTML, "{") {
			t.Errorf("%s: variável sem valor", d.key)
		}
	}
}

func TestRenderEscapesAndFillsOnce(t *testing.T) {
	d, _ := find(Invite)
	m := d.render(Content{"Oi de {convidador}", "{convidador} <b>\n\n{link}\n\nvisite {link}"},
		Vars{"convidador": "{link}<script>\r\nBcc: x", "link": `https://notax.test/?a=1&b="2"`})
	if m.Subject != "Oi de {link}<script> Bcc: x" {
		t.Errorf("assunto: %q", m.Subject)
	}
	for _, bad := range []string{"<script", "<b>", `b="2"`} {
		if strings.Contains(m.HTML, bad) {
			t.Errorf("HTML sem escape: %s", bad)
		}
	}
	if !strings.Contains(m.HTML, "{link}&lt;script&gt;") || strings.Count(m.HTML, "<a href=") != 2 {
		t.Errorf("%s", m.HTML)
	}
}

func TestValidate(t *testing.T) {
	d, _ := find(ShareCode)
	for name, c := range map[string]Content{
		"sem código":         {"Código", "Olá"},
		"código no assunto":  {"{codigo}", "{codigo}"},
		"variável estranha":  {"Código", "{codigo} {workspace}"},
		"assunto com quebra": {"a\nBcc: x", "{codigo}"},
		"vazio":              {"", ""},
		"longo":              {"a", "{codigo}" + strings.Repeat("a", maxBody)},
	} {
		if d.validate(c) == nil {
			t.Errorf("%s: aceito", name)
		}
	}
}

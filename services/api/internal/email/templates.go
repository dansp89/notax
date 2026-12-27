package email

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"notax/api/internal/core/validation"
	"notax/api/internal/infrastructure/mailer"
)

const (
	PasswordReset     = "password_reset"
	EmailVerification = "email_verification"
	AccessLink        = "access_link"
	EmailChange       = "email_change"
	PasswordChanged   = "password_changed"
	EmailChanged      = "email_changed"
	Invite            = "invite"
	ShareCode         = "share_code"
)

// Vars são os valores que entram no lugar de {nome}.
type Vars map[string]string

type Variable struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	sample   string // {app} vira o endereço da instalação
}

type definition struct {
	key, label, when string
	button           string // texto do botão, quando {link} está sozinho em um parágrafo
	variables        []Variable
	subject, body    string
}

func link(path string, required bool) Variable {
	return Variable{"link", "Endereço que a pessoa abre", required, "{app}/" + path}
}

var definitions = []definition{
	{EmailVerification, "Confirmar e-mail", "Quando alguém cria a conta.", "Confirmar e-mail",
		[]Variable{link("confirmar-email#token=exemplo", true)},
		"Confirme seu e-mail no NotaX",
		"Abra o link para confirmar seu e-mail:\n\n{link}\n\nSe você não criou uma conta no NotaX, ignore esta mensagem."},
	{PasswordReset, "Redefinir senha", "Quando alguém usa \"Esqueci a senha\".", "Criar nova senha",
		[]Variable{link("redefinir-senha#token=exemplo", true)},
		"Redefina sua senha do NotaX",
		"Recebemos um pedido para redefinir sua senha.\n\nAbra o link para criar uma nova senha:\n\n{link}\n\nSe não foi você, ignore esta mensagem."},
	{AccessLink, "Primeiro acesso", "Quando você cadastra uma pessoa sem senha ou envia um link de acesso.", "Criar minha senha",
		[]Variable{link("redefinir-senha#token=exemplo", true)},
		"Seu acesso ao NotaX",
		"Há uma conta do NotaX para este e-mail.\n\nAbra o link para criar a sua senha:\n\n{link}\n\nSe não esperava esta mensagem, ignore-a."},
	{Invite, "Convite para workspace", "Quando um proprietário convida quem ainda não tem conta.", "Aceitar convite",
		[]Variable{link("convite#token=exemplo", true), {"convidador", "Quem convidou", false, "Ana Souza"}, {"workspace", "Nome do workspace", false, "Mercado Exemplo"}},
		"Convite para o NotaX",
		"{convidador} convidou você para o workspace \"{workspace}\" no NotaX.\n\nAbra o link para aceitar:\n\n{link}\n\nSe não esperava este convite, ignore esta mensagem."},
	// Nada escrito por usuários entra nesta mensagem, para que ela não sirva a golpes.
	{ShareCode, "Código do contador", "Quando o contador abre o link de um pacote.", "",
		[]Variable{{"codigo", "Código de seis dígitos", true, "123456"}, {"mes", "Mês do pacote", false, "12/2026"}, {"minutos", "Validade do código", false, "10"}},
		"Seu código de acesso do NotaX",
		"Seu código para abrir o pacote contábil de {mes} é:\n\n{codigo}\n\nEle vale por {minutos} minutos. Não o informe a ninguém. Se você não pediu este código, ignore a mensagem."},
	{EmailChange, "Confirmar novo e-mail", "Quando alguém troca o e-mail da conta. Vai para o novo endereço.", "Confirmar novo e-mail",
		[]Variable{link("confirmar-novo-email#token=exemplo", true)},
		"Confirme seu novo e-mail no NotaX",
		"Recebemos um pedido para usar este endereço em uma conta do NotaX.\n\nAbra o link para confirmar a troca:\n\n{link}\n\nSe não foi você, ignore esta mensagem."},
	{EmailChanged, "Aviso de e-mail alterado", "Depois da troca. Vai para o endereço antigo.", "", []Variable{},
		"O e-mail da sua conta do NotaX foi alterado",
		"Sua conta do NotaX passou a usar outro endereço de e-mail. Este não serve mais para entrar.\n\nSe não foi você, fale com quem administra a instalação."},
	{PasswordChanged, "Aviso de senha alterada", "Depois que a senha muda.", "Criar nova senha",
		[]Variable{link("recuperar-acesso", false)},
		"Sua senha do NotaX foi alterada",
		"A senha da sua conta foi alterada e as outras sessões foram encerradas.\n\nSe não foi você, crie uma nova senha agora:\n\n{link}"},
}

func find(key string) (definition, bool) {
	i := slices.IndexFunc(definitions, func(d definition) bool { return d.key == key })
	if i < 0 {
		return definition{}, false
	}
	return definitions[i], true
}

func (d definition) samples(appURL string) Vars {
	out := Vars{}
	for _, v := range d.variables {
		out[v.Name] = strings.ReplaceAll(v.sample, "{app}", appURL)
	}
	return out
}

// Content é o que se edita em um modelo.
type Content struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func (c Content) clean() Content {
	return Content{strings.TrimSpace(c.Subject), strings.TrimSpace(strings.ReplaceAll(c.Body, "\r\n", "\n"))}
}

const maxSubject, maxBody = 150, 4000

func (d definition) validate(c Content) error {
	v := validation.Errors{}
	check := func(field, value string, limit int, multiline bool) {
		control := func(r rune) bool { return unicode.IsControl(r) && (!multiline || r != '\n' && r != '\t') }
		switch {
		case value == "":
			v[field] = "Campo obrigatório."
		case !utf8.ValidString(value) || strings.ContainsFunc(value, control):
			v[field] = "Contém caracteres inválidos."
		case utf8.RuneCountInString(value) > limit:
			v[field] = fmt.Sprintf("Use no máximo %d caracteres.", limit)
		}
		if v[field] != "" {
			return
		}
		for _, name := range placeholder.FindAllString(value, -1) {
			if !slices.ContainsFunc(d.variables, func(x Variable) bool { return "{"+x.Name+"}" == name }) {
				v[field] = name + " não existe neste modelo."
				return
			}
		}
	}
	check("subject", c.Subject, maxSubject, false)
	check("body", c.Body, maxBody, true)
	for _, x := range d.variables {
		name := "{" + x.Name + "}"
		// O assunto aparece em notificações e na lista: segredos ficam só no texto.
		if x.Required && v["subject"] == "" && strings.Contains(c.Subject, name) {
			v["subject"] = "Use " + name + " só no texto."
		}
		if x.Required && v["body"] == "" && !strings.Contains(c.Body, name) {
			v["body"] = "Mantenha " + name + " no texto: sem isso, a mensagem não serve."
		}
		// Colado a um endereço, o segredo iria para outro site quando alguém clicasse.
		if x.Required && v["body"] == "" && glued(name).MatchString(c.Body) {
			v["body"] = "Deixe " + name + " separado por espaços ou em uma linha própria."
		}
	}
	return v.Err()
}

var (
	placeholder = regexp.MustCompile(`\{[^{}\s]+\}`)
	paragraphs  = regexp.MustCompile(`\n[ \t]*\n\s*`)
)

func glued(name string) *regexp.Regexp {
	name = regexp.QuoteMeta(name)
	return regexp.MustCompile(`\S` + name + `|` + name + `[).,;:!]*[^\s).,;:!]`)
}

// fill troca as variáveis de uma só vez: um valor que contenha {link} não é trocado de novo.
func fill(text string, vars Vars, value func(name, v string) string) string {
	return placeholder.ReplaceAllStringFunc(text, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := vars[name]; ok {
			return value(name, v)
		}
		return m
	})
}

func (d definition) render(c Content, vars Vars) mailer.Message {
	plain := func(_, v string) string { return v }
	return mailer.Message{
		Subject: strings.Join(strings.Fields(fill(c.Subject, vars, plain)), " "),
		Text:    fill(c.Body, vars, plain) + "\n",
		HTML:    d.html(c.Body, vars),
	}
}

// html aceita somente texto: o que vier no modelo ou nas variáveis é escapado.
// Os estilos ficam em cada elemento, porque muitos leitores de e-mail ignoram o resto.
func (d definition) html(body string, vars Vars) string {
	const p = `<p style="margin:0 0 16px;font-size:16px;line-height:24px;color:#27272a">`
	var b strings.Builder
	for _, part := range paragraphs.Split(body, -1) {
		switch name := strings.Trim(strings.TrimSpace(part), "{}"); {
		case strings.TrimSpace(part) == "{link}" && vars["link"] != "" && d.button != "":
			url := html.EscapeString(vars["link"])
			fmt.Fprintf(&b, `<p style="margin:24px 0 12px"><a href="%s" style="display:inline-block;padding:14px 24px;border-radius:12px;background-color:#c2410c;color:#ffffff;font-size:16px;font-weight:bold;text-decoration:none">%s</a></p>`, url, html.EscapeString(d.button))
			fmt.Fprintf(&b, `<p style="margin:0 0 24px;font-size:13px;line-height:20px;color:#71717a;word-break:break-all">Se o botão não abrir, copie o endereço: %s</p>`, url)
		case strings.TrimSpace(part) == "{codigo}" && vars[name] != "":
			fmt.Fprintf(&b, `<p style="margin:24px 0;padding:16px;border-radius:12px;background-color:#fff7ed;color:#c2410c;font-size:32px;line-height:40px;font-weight:bold;letter-spacing:8px;text-align:center">%s</p>`, html.EscapeString(vars[name]))
		default:
			text := fill(html.EscapeString(part), vars, func(name, v string) string {
				v = html.EscapeString(v)
				if name == "link" {
					return `<a href="` + v + `" style="color:#c2410c;word-break:break-all">` + v + `</a>`
				}
				return v
			})
			b.WriteString(p + strings.ReplaceAll(text, "\n", "<br>") + "</p>")
		}
	}
	return `<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>` +
		`<body style="margin:0;padding:0;background-color:#f4f4f5"><div style="padding:32px 16px;background-color:#f4f4f5;font-family:Arial,Helvetica,sans-serif">` +
		`<div style="max-width:560px;margin:0 auto">` +
		`<p style="margin:0 0 20px;font-size:26px;line-height:32px;font-weight:bold;color:#18181b">Nota<span style="color:#ea580c">X</span></p>` +
		`<div style="padding:32px 28px 16px;border-radius:16px;background-color:#ffffff">` + b.String() + `</div>` +
		`<p style="margin:20px 0 0;font-size:13px;line-height:20px;color:#71717a">Mensagem automática. Não é preciso responder.</p>` +
		`</div></div></body></html>`
}

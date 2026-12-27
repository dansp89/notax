// Package email guarda o servidor e os modelos das mensagens e as envia.
package email

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/infrastructure/config"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/mailer"
	"notax/api/internal/infrastructure/ratelimit"
)

const sealPurpose, sealContext = "notax/smtp-password/v1", "email_server"

type Service struct {
	pool        *pgxpool.Pool
	limiter     *ratelimit.Limiter
	mail        mailer.Mailer
	environment config.SMTP // vale enquanto nada for configurado na tela
	key, appURL string
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, m mailer.Mailer, cfg config.Config) *Service {
	return &Service{pool, limiter, m, cfg.SMTP, cfg.AppSecret, cfg.AppURL}
}

// Send monta o modelo e envia. É chamado pela fila, que repete em caso de falha.
func (s *Service) Send(ctx context.Context, to, key string, vars Vars) error {
	d, ok := find(key)
	if !ok {
		return fmt.Errorf("modelo de e-mail desconhecido: %s", key)
	}
	c := Content{d.subject, d.body}
	err := s.pool.QueryRow(ctx, `SELECT subject, body FROM email_templates WHERE key = $1`, key).Scan(&c.Subject, &c.Body)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	server, err := s.current(ctx)
	if err != nil {
		return err
	}
	smtp, err := s.open(server)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, smtp, to, d.render(c, vars))
}

// Server é a configuração vista na tela. A senha nunca é devolvida.
type Server struct {
	Source      string     `json:"source"` // custom ou environment
	Host        string     `json:"host"`
	Port        int        `json:"port"`
	Security    string     `json:"security"`
	Username    string     `json:"username"`
	PasswordSet bool       `json:"passwordSet"`
	FromName    string     `json:"fromName"`
	FromEmail   string     `json:"fromEmail"`
	UpdatedAt   *time.Time `json:"updatedAt"`
	sealed      []byte
}

func (s *Service) current(ctx context.Context) (Server, error) {
	out := Server{Source: "custom"}
	err := s.pool.QueryRow(ctx, `SELECT host, port, security, username, password, from_name, from_email, updated_at FROM email_server`).
		Scan(&out.Host, &out.Port, &out.Security, &out.Username, &out.sealed, &out.FromName, &out.FromEmail, &out.UpdatedAt)
	if !errors.Is(err, pgx.ErrNoRows) {
		out.PasswordSet = out.sealed != nil
		return out, err
	}
	e := s.environment
	out = Server{Source: "environment", Host: e.Host, Security: e.TLS, Username: e.User, PasswordSet: e.Password != "", FromEmail: e.From}
	out.Port, _ = strconv.Atoi(e.Port)
	if from, err := mail.ParseAddress(e.From); err == nil {
		out.FromName, out.FromEmail = from.Name, from.Address
	}
	return out, nil
}

func (s *Service) open(v Server) (config.SMTP, error) {
	if v.Source == "environment" {
		return s.environment, nil
	}
	out := smtpOf(v)
	if v.sealed != nil {
		plain, err := secret.Open(s.key, sealPurpose, sealContext, v.sealed)
		if err != nil {
			return out, &mailer.Failure{Message: "A senha guardada não pôde ser lida. Digite-a de novo.", Err: err}
		}
		out.Password = string(plain)
	}
	return out, nil
}

func smtpOf(v Server) config.SMTP {
	return config.SMTP{Host: v.Host, Port: strconv.Itoa(v.Port), User: v.Username, TLS: v.Security,
		From: (&mail.Address{Name: v.FromName, Address: v.FromEmail}).String()}
}

func (s *Service) Server(ctx context.Context) (Server, error) { return s.current(ctx) }

// ServerInput sem senha mantém a guardada, desde que servidor e usuário sejam os mesmos.
type ServerInput struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Security  string `json:"security"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	FromName  string `json:"fromName"`
	FromEmail string `json:"fromEmail"`
}

var hostname = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$`)

func (s *Service) resolve(ctx context.Context, in ServerInput) (config.SMTP, Server, error) {
	v := validation.Errors{}
	out := Server{Source: "custom", Host: strings.ToLower(strings.TrimSpace(in.Host)), Port: in.Port, Security: in.Security, Username: strings.TrimSpace(in.Username)}
	out.FromName, out.FromEmail = v.Name("fromName", in.FromName), v.Email("fromEmail", in.FromEmail)
	if len(out.Host) > 253 || !hostname.MatchString(out.Host) && net.ParseIP(out.Host) == nil {
		v["host"] = "Informe só o endereço, como smtp.exemplo.com."
	}
	if in.Port < 1 || in.Port > 65535 {
		v["port"] = "Use um número de 1 a 65535."
	}
	switch in.Security {
	case "starttls", "tls":
	case "none":
		if out.Username != "" {
			v["security"] = "Com usuário e senha, use STARTTLS ou SSL/TLS."
		}
	default:
		v["security"] = "Use starttls, tls ou none."
	}
	if len(out.Username) > 254 || strings.ContainsFunc(out.Username, unicode.IsControl) {
		v["username"] = "Usuário inválido."
	}
	if len(in.Password) > 1024 || strings.ContainsFunc(in.Password, unicode.IsControl) {
		v["password"] = "Senha inválida."
	}
	smtp := smtpOf(out)
	if out.Username != "" && in.Password == "" {
		before, err := s.current(ctx)
		if err != nil {
			return smtp, out, err
		}
		switch {
		case !before.PasswordSet:
			v["password"] = "Informe a senha."
		// Sem isto, bastaria apontar para outro servidor para receber a senha guardada.
		case before.Host != out.Host || before.Port != out.Port || before.Username != out.Username:
			v["password"] = "Digite a senha de novo ao mudar o servidor, a porta ou o usuário."
		default:
			old, err := s.open(before)
			if err != nil {
				v["password"] = "A senha guardada não pôde ser lida. Digite-a de novo."
			}
			in.Password = old.Password
		}
	}
	if out.Username != "" {
		smtp.Password = in.Password
	}
	out.PasswordSet = smtp.Password != ""
	return smtp, out, v.Err()
}

func (s *Service) SetServer(ctx context.Context, actor identity.ID, in ServerInput) (Server, error) {
	smtp, v, err := s.resolve(ctx, in)
	if err != nil {
		return v, err
	}
	if smtp.User != "" {
		if v.sealed, err = secret.Seal(s.key, sealPurpose, sealContext, []byte(smtp.Password)); err != nil {
			return v, err
		}
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id identity.ID
		if err := tx.QueryRow(ctx, `
			INSERT INTO email_server (id, host, port, security, username, password, from_name, from_email) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (only_one) DO UPDATE SET host = excluded.host, port = excluded.port, security = excluded.security, username = excluded.username,
				password = excluded.password, from_name = excluded.from_name, from_email = excluded.from_email, updated_at = now()
			RETURNING id, updated_at`, identity.New(), v.Host, v.Port, v.Security, v.Username, v.sealed, v.FromName, v.FromEmail).Scan(&id, &v.UpdatedAt); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "email.server_changed", EntityType: "email_server", EntityID: id, IP: httpx.Info(ctx).IP,
			Metadata: map[string]any{"host": v.Host, "port": v.Port, "security": v.Security, "passwordChanged": in.Password != ""}})
	})
	return v, err
}

// RemoveServer volta às variáveis de ambiente.
func (s *Service) RemoveServer(ctx context.Context, actor identity.ID) (Server, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id identity.ID
		err := tx.QueryRow(ctx, `DELETE FROM email_server RETURNING id`).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "email.server_removed", EntityType: "email_server", EntityID: id, IP: httpx.Info(ctx).IP})
	})
	if err != nil {
		return Server{}, err
	}
	return s.current(ctx)
}

type Template struct {
	Key       string     `json:"key"`
	Label     string     `json:"label"`
	When      string     `json:"when"`
	Variables []Variable `json:"variables"`
	Content
	Default   Content    `json:"default"`
	UpdatedAt *time.Time `json:"updatedAt"` // nulo no texto padrão
}

func (s *Service) Templates(ctx context.Context) ([]Template, error) {
	out := make([]Template, len(definitions))
	for i, d := range definitions {
		c := Content{d.subject, d.body}
		out[i] = Template{Key: d.key, Label: d.label, When: d.when, Variables: d.variables, Content: c, Default: c}
	}
	rows, err := s.pool.Query(ctx, `SELECT key, subject, body, updated_at FROM email_templates`)
	if err != nil {
		return nil, err
	}
	var key string
	var c Content
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&key, &c.Subject, &c.Body, &at}, func() error {
		for i := range out {
			if out[i].Key == key {
				changed := at
				out[i].Content, out[i].UpdatedAt = c, &changed
			}
		}
		return nil
	})
	return out, err
}

// SetTemplate grava o texto. Igual ao padrão, deixa de ser uma alteração e
// passa a acompanhar o padrão nas próximas versões.
func (s *Service) SetTemplate(ctx context.Context, actor identity.ID, key string, c Content) error {
	d, ok := find(key)
	if !ok {
		return apperr.NotFound()
	}
	c = c.clean()
	if err := d.validate(c); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id identity.ID
		var err error
		restored := c == Content{d.subject, d.body}
		if restored {
			err = tx.QueryRow(ctx, `DELETE FROM email_templates WHERE key = $1 RETURNING id`, key).Scan(&id)
		} else {
			err = tx.QueryRow(ctx, `
				INSERT INTO email_templates (id, key, subject, body) VALUES ($1, $2, $3, $4)
				ON CONFLICT (key) DO UPDATE SET subject = excluded.subject, body = excluded.body, updated_at = now() RETURNING id`,
				identity.New(), key, c.Subject, c.Body).Scan(&id)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "email.template_changed", EntityType: "email_template", EntityID: id,
			IP: httpx.Info(ctx).IP, Metadata: map[string]any{"key": key, "restored": restored}})
	})
}

type Preview struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

// Preview usa dados de exemplo e aceita um texto ainda incompleto.
func (s *Service) Preview(key string, c Content) (Preview, error) {
	d, ok := find(key)
	if !ok {
		return Preview{}, apperr.NotFound()
	}
	if len(c.Subject) > 4*maxSubject || len(c.Body) > 4*maxBody {
		return Preview{}, apperr.Validation(map[string]string{"body": "O texto é longo demais."})
	}
	m := d.render(c.clean(), d.samples(s.appURL))
	return Preview{m.Subject, m.HTML}, nil
}

// Test verifica o que está na tela, antes de salvar. Sem Server, usa o que está em
// vigor. Com To, também envia uma mensagem: a do modelo ou uma simples.
type Test struct {
	To       string        `json:"to"`
	Server   *ServerInput  `json:"server"`
	Template *TemplateTest `json:"template"`
}

type TemplateTest struct {
	Key string `json:"key"`
	Content
}

var testRule = ratelimit.Rule{Name: "email-test", Limit: 20, Window: 10 * time.Minute}

func (s *Service) target(ctx context.Context, actor identity.ID, in *ServerInput) (config.SMTP, error) {
	if err := s.limiter.Allow(ctx, testRule, actor.String()); err != nil {
		return config.SMTP{}, err
	}
	if in != nil {
		smtp, _, err := s.resolve(ctx, *in)
		return smtp, err
	}
	v, err := s.current(ctx)
	if err != nil {
		return config.SMTP{}, err
	}
	return s.open(v)
}

// testTimeout fica abaixo do limite de resposta da API.
const testTimeout = 20 * time.Second

// explain mostra o motivo a quem administra, em vez de um erro interno.
func explain(err error) error {
	if f, ok := errors.AsType[*mailer.Failure](err); ok {
		return apperr.New(apperr.KindUnprocessable, "EMAIL_FAILED", f.Message)
	}
	return err
}

func (s *Service) TestConnection(ctx context.Context, actor identity.ID, in *ServerInput) error {
	smtp, err := s.target(ctx, actor, in)
	if err != nil {
		return explain(err)
	}
	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	return explain(s.mail.Check(ctx, smtp))
}

func (s *Service) TestMessage(ctx context.Context, actor identity.ID, in Test) error {
	v := validation.Errors{}
	to := v.Email("to", in.To)
	if err := v.Err(); err != nil {
		return err
	}
	d := definition{body: "Esta é uma mensagem de teste.\n\nSe ela chegou, o NotaX consegue enviar e-mails.", subject: "Teste de envio do NotaX"}
	c := Content{d.subject, d.body}
	if in.Template != nil {
		var ok bool
		if d, ok = find(in.Template.Key); !ok {
			return apperr.NotFound()
		}
		c = in.Template.Content.clean()
		if err := d.validate(c); err != nil {
			return err
		}
		c.Subject = "[Teste] " + c.Subject
	}
	smtp, err := s.target(ctx, actor, in.Server)
	if err != nil {
		return explain(err)
	}
	sending, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	if err := s.mail.Send(sending, smtp, to, d.render(c, d.samples(s.appURL))); err != nil {
		return explain(err)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "email.test_sent", EntityType: "user", EntityID: actor, IP: httpx.Info(ctx).IP})
	})
}

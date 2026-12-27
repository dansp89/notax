// Package mailer envia mensagens por SMTP.
package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strings"
	"time"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/config"
)

// Message leva o mesmo conteúdo em texto e em HTML.
type Message struct{ Subject, Text, HTML string }

type Mailer interface {
	Send(ctx context.Context, server config.SMTP, to string, msg Message) error
	// Check conecta e autentica, sem enviar nada.
	Check(ctx context.Context, server config.SMTP) error
}

// Failure explica a quem administra o que corrigir. Nunca contém a senha.
type Failure struct {
	Message string
	Err     error
}

func (f *Failure) Error() string { return f.Message + ": " + f.Err.Error() }
func (f *Failure) Unwrap() error { return f.Err }

func fail(message string, err error) error { return &Failure{message, err} }

// refused acrescenta a resposta do servidor, que costuma dizer o motivo.
func refused(message string, err error) error {
	if r, ok := errors.AsType[*textproto.Error](err); ok {
		text := []rune(strings.Join(strings.Fields(r.Msg), " "))
		message += fmt.Sprintf(" Resposta do servidor: %d %s", r.Code, string(text[:min(len(text), 200)]))
	}
	return fail(message, err)
}

type SMTP struct{}

func (SMTP) Check(ctx context.Context, server config.SMTP) error {
	c, err := open(ctx, server)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Noop(); err != nil {
		return refused("O servidor encerrou a conexão.", err)
	}
	_ = c.Quit()
	return nil
}

func (SMTP) Send(ctx context.Context, server config.SMTP, to string, msg Message) error {
	from, err := mail.ParseAddress(server.From)
	if err != nil {
		return fail("O remetente não é um e-mail válido.", err)
	}
	raw, err := build(from, to, msg)
	if err != nil {
		return err
	}
	c, err := open(ctx, server)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Mail(from.Address); err != nil {
		return refused("O servidor não aceitou o remetente.", err)
	}
	if err := c.Rcpt(to); err != nil {
		return refused("O servidor não aceitou o destinatário.", err)
	}
	const rejected = "O servidor não aceitou a mensagem."
	w, err := c.Data()
	if err != nil {
		return refused(rejected, err)
	}
	if _, err := w.Write(raw); err != nil {
		return refused(rejected, err)
	}
	if err := w.Close(); err != nil {
		return refused(rejected, err)
	}
	// A mensagem já foi aceita; falha no QUIT não deve provocar reenvio.
	_ = c.Quit()
	return nil
}

func open(ctx context.Context, server config.SMTP) (*smtp.Client, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: server.Host, MinVersion: tls.VersionTLS12}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(server.Host, server.Port))
	if err != nil {
		if _, ok := errors.AsType[*net.DNSError](err); ok {
			return nil, fail("Servidor não encontrado. Confira o endereço.", err)
		}
		return nil, fail("Não foi possível conectar. Confira o endereço e a porta.", err)
	}
	deadline := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, err
	}
	if server.TLS == "tls" {
		secure := tls.Client(conn, tlsCfg)
		if err := secure.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, insecure(err)
		}
		conn = secure
	}
	c, err := smtp.NewClient(conn, server.Host)
	if err != nil {
		conn.Close()
		return nil, refused("O servidor não respondeu como um servidor de e-mail. Confira a porta e a segurança: 587 costuma usar STARTTLS, e 465, SSL/TLS.", err)
	}
	if err := greet(c, server, tlsCfg); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func insecure(err error) error {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return fail("O certificado de segurança do servidor não é válido para este endereço.", err)
	}
	return fail("A conexão segura falhou. Confira a porta e a segurança: 587 costuma usar STARTTLS, e 465, SSL/TLS.", err)
}

func greet(c *smtp.Client, server config.SMTP, tlsCfg *tls.Config) error {
	if server.TLS == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fail("O servidor não oferece STARTTLS nesta porta. Tente SSL/TLS, geralmente na porta 465.", errors.New("STARTTLS ausente"))
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return insecure(err)
		}
	}
	if server.User == "" {
		return nil
	}
	var auth smtp.Auth = smtp.PlainAuth("", server.User, server.Password, server.Host)
	_, offered := c.Extension("AUTH")
	if methods := strings.Fields(strings.ToUpper(offered)); !slices.Contains(methods, "PLAIN") && slices.Contains(methods, "LOGIN") {
		auth = loginAuth{server.User, server.Password}
	}
	if err := c.Auth(auth); err != nil {
		return refused("O servidor recusou o usuário ou a senha. Alguns provedores exigem uma senha de aplicativo.", err)
	}
	return nil
}

// loginAuth atende servidores que só oferecem AUTH LOGIN, como o Outlook.
type loginAuth struct{ user, password string }

func (a loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("conexão sem criptografia")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(prompt []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch p := strings.ToLower(string(prompt)); {
	case strings.HasPrefix(p, "user"):
		return []byte(a.user), nil
	case strings.HasPrefix(p, "pass"):
		return []byte(a.password), nil
	}
	return nil, errors.New("pedido inesperado na autenticação")
}

func build(from *mail.Address, to string, msg Message) ([]byte, error) {
	var b bytes.Buffer
	parts := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@notax>\r\n",
		from, (&mail.Address{Address: to}).String(), mime.QEncoding.Encode("utf-8", msg.Subject),
		time.Now().Format(time.RFC1123Z), identity.New())
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n", parts.Boundary())
	for _, p := range []struct{ kind, content string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		w, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {p.kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		q := quotedprintable.NewWriter(w)
		if _, err := io.WriteString(q, p.content); err != nil {
			return nil, err
		}
		if err := q.Close(); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

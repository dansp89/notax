package mailer

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"testing"

	"notax/api/internal/infrastructure/config"
)

// serve responde a uma conexão conforme o início de cada comando.
func serve(t *testing.T, replies map[string]string) (config.SMTP, <-chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	received := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		io.WriteString(conn, replies[""]+"\r\n")
		r := bufio.NewReader(conn)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			command, _, _ := strings.Cut(strings.TrimSpace(line), " ")
			reply, ok := replies[command]
			if !ok {
				reply = "250 ok"
			}
			io.WriteString(conn, reply+"\r\n")
			if command == "DATA" {
				var b strings.Builder
				for line, _ = r.ReadString('\n'); line != ".\r\n" && line != ""; line, _ = r.ReadString('\n') {
					b.WriteString(line)
				}
				received <- b.String()
				io.WriteString(conn, "250 ok\r\n")
			}
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return config.SMTP{Host: "127.0.0.1", Port: port, TLS: "none", From: "NotaX <n@exemplo.com>"}, received
}

func TestSendBothParts(t *testing.T) {
	server, received := serve(t, map[string]string{"": "220 oi", "DATA": "354 siga"})
	if err := (SMTP{}).Send(context.Background(), server, "a@exemplo.com", Message{"Olá\r\nBcc: x@exemplo.com", "texto é", "<p>é</p>"}); err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(<-received))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Bcc") != "" {
		t.Error("o assunto criou um cabeçalho")
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	r := multipart.NewReader(m.Body, params["boundary"])
	for _, want := range []string{"texto é", "<p>é</p>"} {
		p, err := r.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(p); string(got) != want {
			t.Errorf("%q", got)
		}
	}
}

func TestFailuresExplainWhatToFix(t *testing.T) {
	for name, c := range map[string]struct {
		replies map[string]string
		change  func(*config.SMTP)
		want    string
	}{
		"remetente recusado": {map[string]string{"": "220 oi", "MAIL": "550 5.7.1 dominio sem permissao"}, nil, "remetente. Resposta do servidor: 550 5.7.1"},
		"não é e-mail":       {map[string]string{"": "HTTP/1.1 400"}, nil, "não respondeu como um servidor de e-mail"},
		"sem STARTTLS":       {map[string]string{"": "220 oi"}, func(s *config.SMTP) { s.TLS = "starttls" }, "não oferece STARTTLS"},
		"TLS em porta comum": {map[string]string{"": "220 oi"}, func(s *config.SMTP) { s.TLS = "tls" }, "conexão segura falhou"},
	} {
		server, _ := serve(t, c.replies)
		if c.change != nil {
			c.change(&server)
		}
		f, ok := errors.AsType[*Failure](SMTP{}.Send(context.Background(), server, "a@exemplo.com", Message{"a", "b", "c"}))
		if !ok || !strings.Contains(f.Message, c.want) {
			t.Errorf("%s: %+v", name, f)
		}
	}
}

func TestLoginNeverGoesInClear(t *testing.T) {
	a := loginAuth{"ana", "segredo"}
	if _, _, err := a.Start(&smtp.ServerInfo{TLS: false}); err == nil {
		t.Error("aceitou conexão sem criptografia")
	}
	user, _ := a.Next([]byte("Username:"), true)
	pass, _ := a.Next([]byte("Password:"), true)
	if string(user) != "ana" || string(pass) != "segredo" {
		t.Errorf("%s %s", user, pass)
	}
}

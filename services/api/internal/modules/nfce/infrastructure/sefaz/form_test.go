package sefaz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const formPage = `<form id="frmNavegar" action="consultar.do?acao=x"></form><img id="imgAntiRobo" src="/img/1.jpg">`

func TestConsultationFollowsInnerPage(t *testing.T) {
	inner := `<iframe src="nota.jsp?a=1&amp;b=2"></iframe><iframe src="https://outro.example/x"></iframe>`
	mux := http.NewServeMux()
	mux.HandleFunc("GET /web/form.do", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "S", Value: "1", Path: "/"})
		w.Write([]byte(formPage))
	})
	mux.HandleFunc("GET /img/1.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte("x"))
	})
	mux.HandleFunc("POST /web/consultar.do", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("txtCodigoImpresso") != "AB12" || r.FormValue("txtChaveAcessoNFe") != "123" || r.FormValue("fase") != "1" {
			w.Write([]byte(formPage))
			return
		}
		w.Write([]byte(inner))
	})
	mux.HandleFunc("GET /web/nota.jsp", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("S"); err != nil || r.URL.RawQuery != "a=1&b=2" {
			t.Errorf("sessão ou endereço perdidos: %v", r.URL)
		}
		w.Header().Set("Content-Type", "text/html;charset=ISO-8859-1")
		w.Write([]byte("Emiss\xe3o"))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"))
	c.http = srv.Client()

	submit := func(code string) ([][]byte, string, error) {
		ch, err := c.StartConsultation(context.Background(), srv.URL+"/web/form.do")
		if err != nil || !strings.HasPrefix(ch.Image, "data:image/jpeg;base64,") {
			t.Fatal(ch, err)
		}
		pages, err := c.SubmitConsultation(context.Background(), ch.SessionID, "123", code)
		return pages, ch.SessionID, err
	}
	pages, session, err := submit("AB12")
	if err != nil || len(pages) != 2 || string(pages[1]) != "Emissão" {
		t.Fatalf("%q %v", pages, err)
	}
	if _, err := c.SubmitConsultation(context.Background(), session, "123", "AB12"); !errors.Is(err, ErrSessionExpired) {
		t.Errorf("a sessão vale para um envio: %v", err)
	}
	if pages, _, err := submit("ERRO"); err != nil || len(pages) != 1 {
		t.Errorf("recusa: %d páginas, %v", len(pages), err)
	}
}

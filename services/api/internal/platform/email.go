package platform

import (
	"net/http"

	"notax/api/internal/core/identity"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/httpx"
)

type adminHandler = func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error)

type templateList struct {
	Items []email.Template `json:"items"`
}

type done struct {
	OK bool `json:"ok"`
}

// emailRoutes reserva o servidor à develop: por ele passam os links que trocam a senha
// de qualquer conta, inclusive a dela. Os textos também servem aos superadministradores.
func emailRoutes(mail *email.Service, handle func(string, adminHandler)) {
	develop := onlyDevelop("Só a conta develop configura o servidor de e-mail.")
	handle("GET /platform/email/server", develop(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return mail.Server(r.Context())
	}))
	handle("PUT /platform/email/server", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in email.ServerInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return mail.SetServer(r.Context(), actor, in)
	}))
	handle("DELETE /platform/email/server", develop(func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		return mail.RemoveServer(r.Context(), actor)
	}))
	handle("POST /platform/email/test-connection", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in struct {
			Server *email.ServerInput `json:"server"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return done{true}, mail.TestConnection(r.Context(), actor, in.Server)
	}))
	handle("POST /platform/email/test-message", func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in email.Test
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		send := func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
			return done{true}, mail.TestMessage(r.Context(), actor, in)
		}
		if in.Server != nil {
			send = develop(send)
		}
		return send(w, r, actor)
	})
	templates := func(r *http.Request) (any, error) {
		items, err := mail.Templates(r.Context())
		return templateList{items}, err
	}
	handle("GET /platform/email/templates", func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return templates(r)
	})
	handle("PUT /platform/email/templates/{key}", func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in email.Content
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		if err := mail.SetTemplate(r.Context(), actor, r.PathValue("key"), in); err != nil {
			return nil, err
		}
		return templates(r)
	})
	handle("POST /platform/email/templates/{key}/preview", func(w http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		var in email.Content
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return mail.Preview(r.PathValue("key"), in)
	})
}

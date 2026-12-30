package platform

import (
	"net/http"
	"time"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/vision"
)

// readerRoutes reserva o leitor de fotos à develop: ela paga o serviço e responde por
// aonde as fotos vão.
func readerRoutes(reader *vision.Service, handle func(string, adminHandler)) {
	develop := onlyDevelop("Só a conta develop configura a leitura por inteligência artificial.")
	handle("GET /platform/photo-reader", develop(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return reader.Config(r.Context())
	}))
	handle("PUT /platform/photo-reader", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in vision.Input
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return reader.Set(r.Context(), actor, in)
	}))
	handle("DELETE /platform/photo-reader", develop(func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		return reader.Remove(r.Context(), actor)
	}))
	handle("POST /platform/photo-reader/test", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in struct {
			Reader *vision.Input `json:"reader"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		if err := httpx.ExtendDeadlines(w, time.Minute); err != nil {
			return nil, err
		}
		return reader.Test(r.Context(), actor, in.Reader)
	}))
}

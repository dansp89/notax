// Package transport expõe a busca automática de NF-e por HTTP.
package transport

import (
	"errors"
	"io"
	"net/http"

	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/httpx"
	notes "notax/api/internal/modules/nfce/application"
	"notax/api/internal/modules/nfe/application"
	"notax/api/internal/modules/nfe/certificate"
)

func Routes(s *application.Service, handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	scoped := func(h func(w http.ResponseWriter, r *http.Request, a notes.Actor) (any, error)) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) error {
			ws, err := httpx.Workspace(r)
			if err != nil {
				return err
			}
			out, err := h(w, r, notes.Actor{UserID: authentication.PrincipalFrom(r.Context()).User.ID, WorkspaceID: ws})
			if err != nil {
				return err
			}
			return httpx.WriteJSON(w, http.StatusOK, out)
		})
	}
	handle("GET /nfe/distribution", scoped(func(_ http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		return s.Get(r.Context(), a)
	}))
	handle("PUT /nfe/distribution", scoped(func(w http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		var in application.Options
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return s.Configure(r.Context(), a, in)
	}))
	handle("POST /nfe/distribution/run", scoped(func(_ http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		return s.Run(r.Context(), a)
	}))
	handle("GET /nfe/distribution/pending", scoped(func(_ http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return nil, err
		}
		return s.Pending(r.Context(), a, page)
	}))
	handle("PUT /nfe/certificate", scoped(func(w http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		if err := s.AuthorizeCertificate(r.Context(), a); err != nil {
			return nil, err
		}
		file, password, err := readCertificate(w, r)
		if err != nil {
			return nil, err
		}
		return s.SetCertificate(r.Context(), a, file, password)
	}))
	handle("DELETE /nfe/certificate", scoped(func(_ http.ResponseWriter, r *http.Request, a notes.Actor) (any, error) {
		return s.RemoveCertificate(r.Context(), a)
	}))
}

// readCertificate mantém o arquivo e a senha só na memória.
func readCertificate(w http.ResponseWriter, r *http.Request) (file []byte, password string, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, 2*certificate.MaxSize)
	form, err := r.MultipartReader()
	if err != nil {
		return nil, "", apperr.New(apperr.KindInvalid, "INVALID_CONTENT_TYPE", "Use Content-Type multipart/form-data.")
	}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		var data []byte
		if err == nil {
			data, err = io.ReadAll(part)
		}
		if err != nil {
			return nil, "", apperr.Validation(map[string]string{"file": "O arquivo é grande demais ou o envio foi interrompido."})
		}
		switch part.FormName() {
		case "file":
			file = data
		case "password":
			password = string(data)
		}
	}
	if len(file) == 0 {
		return nil, "", apperr.Validation(map[string]string{"file": "Escolha o arquivo do certificado."})
	}
	return file, password, nil
}

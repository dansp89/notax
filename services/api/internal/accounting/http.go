package accounting

import (
	"net/http"
	"time"

	"notax/api/internal/authentication"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
)

func (s *Service) Routes(handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	scoped := func(h func(w http.ResponseWriter, r *http.Request, a Actor) error) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) error {
			ws, err := httpx.Workspace(r)
			if err != nil {
				return err
			}
			u := authentication.PrincipalFrom(r.Context()).User
			return h(w, r, Actor{UserID: u.ID, WorkspaceID: ws, Name: u.Name})
		})
	}
	// byID atende as rotas que recebem um identificador e devolvem JSON.
	byID := func(h func(r *http.Request, a Actor, id identity.ID) (any, error)) http.HandlerFunc {
		return scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
			id, err := httpx.PathID(r, "id")
			if err != nil {
				return err
			}
			out, err := h(r, a, id)
			if err != nil {
				return err
			}
			return httpx.WriteJSON(w, http.StatusOK, out)
		})
	}

	handle("GET /accounting/pdf-options", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		out, err := s.PDFOptions(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("PUT /accounting/pdf-options", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		var in PDFOptions
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.SetPDFOptions(r.Context(), a, in)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /accounting/metrics", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		q := r.URL.Query()
		out, err := s.Metrics(r.Context(), a, MetricsFilter{From: q.Get("from"), To: q.Get("to"), By: q.Get("by"), Issuer: q.Get("issuer"), Model: q.Get("model")})
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /accounting/metrics/options", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		out, err := s.MetricsOptions(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /fiscal-periods", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.Periods(r.Context(), a, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("POST /fiscal-periods", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		var in struct {
			Competence string `json:"competence"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Open(r.Context(), a, in.Competence)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /fiscal-periods/{id}", byID(func(r *http.Request, a Actor, id identity.ID) (any, error) {
		return s.Period(r.Context(), a, id)
	}))
	handle("GET /fiscal-periods/{id}/summary", byID(func(r *http.Request, a Actor, id identity.ID) (any, error) {
		return s.Summary(r.Context(), a, id)
	}))
	handle("POST /fiscal-periods/{id}/reopen", byID(func(r *http.Request, a Actor, id identity.ID) (any, error) {
		return s.Reopen(r.Context(), a, id)
	}))
	handle("POST /fiscal-periods/{id}/close", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		var in CloseInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.Close(r.Context(), a, id, in)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusAccepted, out)
	}))
	handle("GET /accounting/packages", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.Packages(r.Context(), a, r.URL.Query().Get("periodId"), page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /accounting/packages/{id}", byID(func(r *http.Request, a Actor, id identity.ID) (any, error) {
		return s.Package(r.Context(), a, id)
	}))
	handle("GET /accounting/packages/{id}/download", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		format, err := ParseFormat(r.URL.Query().Get("format"))
		if err != nil {
			return err
		}
		if err := httpx.ExtendDeadlines(w, time.Hour); err != nil {
			return err
		}
		p, file, err := s.Download(r.Context(), a, id, format)
		if err != nil {
			return err
		}
		defer file.Close()
		httpx.Attachment(w, p.FileName, "application/zip", p.Size)
		httpx.Stream(w, file)
		return nil
	}))
}

package sharing

import (
	"net/http"
	"time"

	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/httpx"
)

// cookieName é diferente do usado por contas: as duas sessões não se misturam.
const cookieName = "__Host-notax_share"

func setCookie(w http.ResponseWriter, value string, expires time.Time) {
	c := &http.Cookie{Name: cookieName, Value: value, Path: "/", Expires: expires, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func cookie(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Service) Routes(handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	s.ownerRoutes(handle, require)
	s.portalRoutes(handle)
}

func (s *Service) ownerRoutes(handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	scoped := func(h func(w http.ResponseWriter, r *http.Request, a Actor) (int, any, error)) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) error {
			ws, err := httpx.Workspace(r)
			if err != nil {
				return err
			}
			u := authentication.PrincipalFrom(r.Context()).User
			status, out, err := h(w, r, Actor{UserID: u.ID, WorkspaceID: ws, EmailVerified: u.EmailVerified})
			if err != nil {
				return err
			}
			return httpx.WriteJSON(w, status, out)
		})
	}
	handle("POST /accounting/packages/{id}/shares", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return 0, nil, err
		}
		var in CreateInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return 0, nil, err
		}
		out, err := s.Create(r.Context(), a, id, in)
		return http.StatusCreated, out, err
	}))
	handle("GET /shares", scoped(func(_ http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return 0, nil, err
		}
		q := r.URL.Query()
		out, err := s.List(r.Context(), a, Filter{PeriodID: q.Get("periodId"), Competence: q.Get("competence"), Status: q.Get("status"), Search: q.Get("q")}, page)
		return http.StatusOK, out, err
	}))
	handle("POST /shares/bulk", scoped(func(w http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		var in BulkInput
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return 0, nil, err
		}
		out, err := s.Bulk(r.Context(), a, in)
		return http.StatusOK, out, err
	}))
	handle("POST /shares/{id}/revoke", scoped(func(_ http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return 0, nil, err
		}
		out, err := s.Revoke(r.Context(), a, id)
		return http.StatusOK, out, err
	}))
	// POST porque cada consulta fica na auditoria.
	handle("POST /shares/{id}/link", scoped(func(_ http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return 0, nil, err
		}
		out, err := s.Link(r.Context(), a, id)
		return http.StatusOK, out, err
	}))
	handle("GET /shares/{id}/accesses", scoped(func(_ http.ResponseWriter, r *http.Request, a Actor) (int, any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return 0, nil, err
		}
		page, err := httpx.ParsePage(r)
		if err != nil {
			return 0, nil, err
		}
		out, err := s.Accesses(r.Context(), a, id, page)
		return http.StatusOK, out, err
	}))
}

func (s *Service) portalRoutes(handle func(string, http.HandlerFunc)) {
	// opened aceita a sessão pendente; shared exige o código já conferido.
	opened := func(h func(w http.ResponseWriter, r *http.Request, a Access) error) http.HandlerFunc {
		return httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
			a, err := s.session(r.Context(), cookie(r))
			if err != nil {
				return err
			}
			return h(w, r, a)
		})
	}
	shared := func(h func(w http.ResponseWriter, r *http.Request, a Access) error) http.HandlerFunc {
		return opened(func(w http.ResponseWriter, r *http.Request, a Access) error {
			if !a.Authenticated {
				return apperr.New(apperr.KindUnauthenticated, "SHARE_CODE_REQUIRED", "Informe o código enviado por e-mail.")
			}
			return h(w, r, a)
		})
	}

	handle("POST /public/share-sessions", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Token string `json:"token"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		out, err := s.OpenLink(r.Context(), in.Token, cookie(r))
		if err != nil {
			return err
		}
		if out.token != "" {
			setCookie(w, out.token, out.expires)
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("POST /public/share-otp", opened(func(w http.ResponseWriter, r *http.Request, a Access) error {
		out, err := s.RequestCode(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusAccepted, out)
	}))
	handle("POST /public/share-otp/verify", opened(func(w http.ResponseWriter, r *http.Request, a Access) error {
		var in struct {
			Code string `json:"code"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		token, expires, err := s.Verify(r.Context(), a, in.Code)
		if err != nil {
			return err
		}
		setCookie(w, token, expires)
		return httpx.NoContent(w)
	}))
	handle("POST /public/share-sessions/logout", opened(func(w http.ResponseWriter, r *http.Request, a Access) error {
		if err := s.Logout(r.Context(), a); err != nil {
			return err
		}
		setCookie(w, "", time.Unix(1, 0))
		return httpx.NoContent(w)
	}))
	handle("GET /public/accounting-package", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		out, err := s.Package(r.Context(), a)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /public/accounting-package/documents", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.packages.PackageDocuments(r.Context(), a.WorkspaceID, a.PackageID, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /public/accounting-package/documents/{id}", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		out, err := s.packages.PackageDocument(r.Context(), a.WorkspaceID, a.PackageID, id)
		if err != nil {
			return err
		}
		if err := s.record(r, a, "document_viewed", map[string]any{"documentId": id}); err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /public/accounting-package/files", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		out, err := s.packages.PackageFiles(r.Context(), a.WorkspaceID, a.PackageID, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
	handle("GET /public/accounting-package/files/{id}", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return err
		}
		if err := s.limiter.Allow(r.Context(), ruleDownload, a.ShareID.String()); err != nil {
			return err
		}
		f, data, err := s.packages.OpenPackageFile(r.Context(), a.WorkspaceID, a.PackageID, id)
		if err != nil {
			return err
		}
		if err := s.record(r, a, "file_downloaded", map[string]any{"documentId": f.DocumentID, "name": f.Name}); err != nil {
			return err
		}
		httpx.Attachment(w, f.Name, "application/xml", f.Size)
		_, _ = w.Write(data) // falha aqui significa conexão encerrada pelo cliente
		return nil
	}))
	handle("GET /public/accounting-package/download", shared(func(w http.ResponseWriter, r *http.Request, a Access) error {
		if err := s.limiter.Allow(r.Context(), ruleDownload, a.ShareID.String()); err != nil {
			return err
		}
		if err := httpx.ExtendDeadlines(w, time.Hour); err != nil {
			return err
		}
		p, file, err := s.packages.OpenPackage(r.Context(), a.WorkspaceID, a.PackageID)
		if err != nil {
			return err
		}
		defer file.Close()
		if err := s.record(r, a, "package_downloaded", nil); err != nil {
			return err
		}
		httpx.Attachment(w, p.FileName, "application/zip", p.Size)
		httpx.Stream(w, file)
		return nil
	}))
}

func (s *Service) record(r *http.Request, a Access, action string, details map[string]any) error {
	return record(r.Context(), s.pool, a.WorkspaceID, a.ShareID, action, details)
}

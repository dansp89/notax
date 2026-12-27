package platform

import (
	"log/slog"
	"net/http"
	"time"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/demo"
	"notax/api/internal/infrastructure/httpx"
)

// onlyDevelop recusa os superadministradores.
func onlyDevelop(message string) func(adminHandler) adminHandler {
	return func(h adminHandler) adminHandler {
		return func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
			if role := authentication.PrincipalFrom(r.Context()).User.SystemRole; role == nil || *role != authentication.SystemRoleDevelop {
				return nil, apperr.New(apperr.KindForbidden, "DEVELOP_REQUIRED", message)
			}
			return h(w, r, actor)
		}
	}
}

// demoRoutes são só da develop: nem os superadministradores as usam.
func (s service) demoRoutes(d *demo.Demo, handle func(string, adminHandler)) {
	develop := onlyDevelop("Só a conta develop cria ou apaga a demonstração.")
	// A demonstração já mudou quando o registro é feito: falhar aqui esconderia a senha.
	record := func(r *http.Request, actor identity.ID, action string, t demo.Totals) {
		if err := audit.Record(r.Context(), s.pool, audit.Entry{ActorID: actor, Action: action, EntityType: "demo", EntityID: actor, IP: httpx.Info(r.Context()).IP,
			Metadata: map[string]any{"users": t.Users, "workspaces": t.Workspaces, "notes": t.Notes, "realNotes": t.Others}}); err != nil {
			slog.ErrorContext(r.Context(), "falha ao registrar a demonstração na auditoria", "action", action, "error", err)
		}
	}
	handle("GET /platform/demo", develop(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return d.Status(r.Context())
	}))
	handle("POST /platform/demo", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in struct {
			Password string `json:"password"`
			Replace  bool   `json:"replace"`
			Force    bool   `json:"force"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		if err := httpx.ExtendDeadlines(w, 3*time.Minute); err != nil {
			return nil, err
		}
		var out demo.Created
		var err error
		if in.Replace {
			out, err = d.Recreate(r.Context(), in.Password, in.Force)
		} else {
			out, err = d.Create(r.Context(), in.Password)
		}
		if err != nil {
			return nil, err
		}
		record(r, actor, "demo.created", out.Totals)
		return out, nil
	}))
	handle("DELETE /platform/demo", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		if err := httpx.ExtendDeadlines(w, 3*time.Minute); err != nil {
			return nil, err
		}
		t, err := d.Remove(r.Context(), r.URL.Query().Get("force") == "true")
		if err != nil {
			return nil, err
		}
		if t.Users > 0 {
			record(r, actor, "demo.removed", t)
		}
		return d.Status(r.Context())
	}))
}

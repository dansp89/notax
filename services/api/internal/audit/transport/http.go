// Package transport expõe a consulta da auditoria do workspace.
package transport

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/authorization"
	"notax/api/internal/infrastructure/httpx"
)

func Routes(pool *pgxpool.Pool, handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	handle("GET /audit-logs", require(func(w http.ResponseWriter, r *http.Request) error {
		ws, err := httpx.Workspace(r)
		if err != nil {
			return err
		}
		page, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		user := authentication.PrincipalFrom(r.Context()).User.ID
		if _, err := authorization.Require(r.Context(), pool, user, ws, authorization.AuditRead); err != nil {
			return err
		}
		out, err := audit.List(r.Context(), pool, ws, page)
		if err != nil {
			return err
		}
		return httpx.WriteJSON(w, http.StatusOK, out)
	}))
}

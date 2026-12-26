// Package platform reúne o que só a conta develop faz: administrar a instalação.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/settings"
)

type User struct {
	ID             identity.ID `json:"id"`
	Name           string      `json:"name"`
	Email          string      `json:"email"`
	EmailVerified  bool        `json:"emailVerified"`
	SystemRole     *string     `json:"systemRole"`
	WorkspaceCount int         `json:"workspaceCount"`
	CreatedAt      time.Time   `json:"createdAt"`
	SuspendedAt    *time.Time  `json:"suspendedAt"`
}

const userSelect = `
	SELECT u.id, u.name, u.email, u.email_verified_at IS NOT NULL, u.system_role,
	       (SELECT count(*) FROM workspace_members m WHERE m.user_id = u.id), u.created_at, u.suspended_at
	FROM users u `

type service struct{ pool *pgxpool.Pool }

func Routes(pool *pgxpool.Pool, handle func(string, http.HandlerFunc), require func(httpx.HandlerFunc) http.HandlerFunc) {
	s := service{pool}
	develop := func(h func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error)) http.HandlerFunc {
		return require(func(w http.ResponseWriter, r *http.Request) error {
			u := authentication.PrincipalFrom(r.Context()).User
			if u.SystemRole == nil || *u.SystemRole != authentication.SystemRoleDevelop {
				return apperr.Forbidden()
			}
			out, err := h(w, r, u.ID)
			if err != nil {
				return err
			}
			return httpx.WriteJSON(w, http.StatusOK, out)
		})
	}
	handle("GET /platform/settings", develop(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return s.settings(r.Context())
	}))
	handle("PATCH /platform/settings", develop(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in struct {
			Values map[string]json.RawMessage `json:"values"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		if err := s.change(r.Context(), actor, in.Values); err != nil {
			return nil, err
		}
		return s.settings(r.Context())
	}))
	handle("GET /platform/users", develop(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return nil, err
		}
		return s.users(r.Context(), page)
	}))
	suspend := func(suspended bool) http.HandlerFunc {
		return develop(func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
			id, err := httpx.PathID(r, "id")
			if err != nil {
				return nil, err
			}
			return s.suspend(r.Context(), actor, id, suspended)
		})
	}
	handle("POST /platform/users/{id}/suspend", suspend(true))
	handle("POST /platform/users/{id}/reactivate", suspend(false))
}

type settingsList struct {
	Items []settings.Entry `json:"items"`
}

func (s service) settings(ctx context.Context) (settingsList, error) {
	items, err := settings.All(ctx, s.pool)
	return settingsList{items}, err
}

func (s service) change(ctx context.Context, actor identity.ID, values map[string]json.RawMessage) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		changed, err := settings.Change(ctx, tx, values)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(changed))
		for key := range changed {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			c := changed[key]
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "setting.changed", EntityType: "system_setting", EntityID: c.ID,
				IP: httpx.Info(ctx).IP, Metadata: map[string]any{"key": key, "from": c.From, "to": c.To}}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s service) users(ctx context.Context, page httpx.Page) (httpx.List[User], error) {
	rows, err := s.pool.Query(ctx, userSelect+`WHERE $1::text = '' OR u.id < $1::text ORDER BY u.id DESC LIMIT $2`, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[User]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[User])
	return httpx.NewList(items, page, func(u User) identity.ID { return u.ID }), err
}

// suspend encerra as sessões na hora. Os dados da pessoa não são alterados.
func (s service) suspend(ctx context.Context, actor, id identity.ID, suspended bool) (User, error) {
	var out User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var role *string
		var before bool
		err := tx.QueryRow(ctx, `SELECT system_role, suspended_at IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&role, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if role != nil {
			return apperr.New(apperr.KindForbidden, "DEVELOP_PROTECTED", "A conta develop não pode ser suspensa.")
		}
		if before != suspended {
			action := "user.reactivated"
			if suspended {
				action = "user.suspended"
				if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET suspended_at = CASE WHEN $2 THEN now() END, updated_at = now() WHERE id = $1`, id, suspended); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: action, EntityType: "user", EntityID: id, IP: httpx.Info(ctx).IP}); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, userSelect+`WHERE u.id = $1`, id)
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[User])
		return err
	})
	return out, err
}

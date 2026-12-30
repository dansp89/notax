// Package platform reúne o que só a develop e os superadministradores fazem: administrar a instalação.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/demo"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/settings"
	"notax/api/internal/vision"
	"notax/api/internal/workspace"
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

type service struct {
	pool *pgxpool.Pool
	auth *authentication.Service
}

func Routes(pool *pgxpool.Pool, auth *authentication.Service, mail *email.Service, reader *vision.Service, d *demo.Demo, handle func(string, http.HandlerFunc)) {
	s := service{pool, auth}
	admin := func(h adminHandler) http.HandlerFunc {
		return auth.Require(func(w http.ResponseWriter, r *http.Request) error {
			u := authentication.PrincipalFrom(r.Context()).User
			if u.SystemRole == nil {
				return apperr.Forbidden()
			}
			out, err := h(w, r, u.ID)
			if err != nil {
				return err
			}
			return httpx.WriteJSON(w, http.StatusOK, out)
		})
	}
	adminRoute := func(pattern string, h adminHandler) { handle(pattern, admin(h)) }
	emailRoutes(mail, adminRoute)
	readerRoutes(reader, adminRoute)
	s.demoRoutes(d, adminRoute)
	handle("GET /platform/settings", admin(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		return s.settings(r.Context())
	}))
	handle("PATCH /platform/settings", admin(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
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
	handle("GET /platform/users", admin(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		page, err := httpx.ParsePage(r)
		if err != nil {
			return nil, err
		}
		q := r.URL.Query()
		search := strings.TrimSpace(q.Get("q"))
		if len(search) > 200 || !utf8.ValidString(search) || strings.ContainsRune(search, 0) {
			return nil, apperr.Validation(map[string]string{"q": "Use um texto de até 200 caracteres."})
		}
		return s.users(r.Context(), page, search, q.Get("status"))
	}))
	handle("POST /platform/users", admin(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		var in newUser
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return s.create(r.Context(), actor, in)
	}))
	handle("GET /platform/users/{id}", admin(func(_ http.ResponseWriter, r *http.Request, _ identity.ID) (any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return nil, err
		}
		return s.user(r.Context(), id)
	}))
	handle("PATCH /platform/users/{id}", admin(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return nil, err
		}
		var in authentication.AdminUpdate
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return s.manage(r.Context(), actor, id, func(tx pgx.Tx, _ User) (string, map[string]any, error) {
			emailChanged, err := s.auth.UpdateAccount(r.Context(), tx, id, in)
			if err == nil && emailChanged && id != actor {
				_, err = tx.Exec(r.Context(), `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id)
			}
			return "user.updated", map[string]any{"emailChanged": emailChanged}, err
		})
	}))
	handle("PUT /platform/users/{id}/super-admin", admin(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return nil, err
		}
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return s.setSuperAdmin(r.Context(), actor, id, in.Enabled)
	}))
	handle("POST /platform/users/{id}/password", admin(func(w http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return nil, err
		}
		var in struct {
			Password string `json:"password"`
		}
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return nil, err
		}
		return s.manage(r.Context(), actor, id, func(tx pgx.Tx, u User) (string, map[string]any, error) {
			return "user.password_set", nil, s.auth.SetPassword(r.Context(), tx, id, u.Email, in.Password)
		})
	}))
	handle("POST /platform/users/{id}/access-link", admin(func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			return nil, err
		}
		return s.sendAccessLink(r.Context(), actor, id)
	}))
	suspend := func(suspended bool) http.HandlerFunc {
		return admin(func(_ http.ResponseWriter, r *http.Request, actor identity.ID) (any, error) {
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

func (s service) users(ctx context.Context, page httpx.Page, search, status string) (httpx.List[User], error) {
	switch status {
	case "", "active", "pending", "suspended":
	default:
		return httpx.List[User]{}, apperr.Validation(map[string]string{"status": "Use active, pending ou suspended."})
	}
	rows, err := s.pool.Query(ctx, userSelect+`
		WHERE ($1::text = '' OR u.id < $1::text) AND ($3::text = '' OR strpos(lower(u.name || ' ' || u.email), lower($3)) > 0)
		  AND ($4::text = '' OR $4 = CASE WHEN u.suspended_at IS NOT NULL THEN 'suspended' WHEN u.email_verified_at IS NULL THEN 'pending' ELSE 'active' END)
		ORDER BY u.id DESC LIMIT $2`, page.Cursor, page.Limit+1, search, status)
	if err != nil {
		return httpx.List[User]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[User])
	return httpx.NewList(items, page, func(u User) identity.ID { return u.ID }), err
}

// protect impede que alguém assuma ou derrube uma conta igual ou superior à sua: a
// develop só muda no próprio perfil, e um superadministrador, só pela develop.
func protect(ctx context.Context, tx pgx.Tx, actor identity.ID, target *string) error {
	if target == nil {
		return nil
	}
	if *target == authentication.SystemRoleDevelop {
		return apperr.New(apperr.KindForbidden, "DEVELOP_PROTECTED", "A conta develop só é alterada no próprio perfil e não pode ser suspensa.")
	}
	return requireDevelop(ctx, tx, actor)
}

func requireDevelop(ctx context.Context, tx pgx.Tx, actor identity.ID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT system_role IS NOT DISTINCT FROM 'develop' FROM users WHERE id = $1`, actor).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.New(apperr.KindForbidden, "DEVELOP_REQUIRED", "Só a conta develop altera superadministradores.")
	}
	return nil
}

// setSuperAdmin concede ou retira o alcance de toda a instalação.
func (s service) setSuperAdmin(ctx context.Context, actor, id identity.ID, enabled bool) (User, error) {
	return s.manage(ctx, actor, id, func(tx pgx.Tx, _ User) (string, map[string]any, error) {
		if err := requireDevelop(ctx, tx, actor); err != nil {
			return "", nil, err
		}
		_, err := tx.Exec(ctx, `UPDATE users SET system_role = CASE WHEN $2 THEN 'super_admin' END, updated_at = now() WHERE id = $1`, id, enabled)
		return "user.super_admin_changed", map[string]any{"enabled": enabled}, err
	})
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
		if err := protect(ctx, tx, actor, role); err != nil {
			return err
		}
		if before != suspended {
			action := "user.reactivated"
			if suspended {
				action = "user.suspended"
				if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
					return err
				}
				if err := workspace.RevokeShares(ctx, tx, actor, id, ""); err != nil {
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
		out, err = getUser(ctx, tx, id)
		return err
	})
	return out, err
}

// lockUser impede que o papel da conta mude entre a conferência e a alteração.
func lockUser(ctx context.Context, tx pgx.Tx, id identity.ID) (User, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, id); err != nil {
		return User{}, err
	}
	return getUser(ctx, tx, id)
}

func getUser(ctx context.Context, tx pgx.Tx, id identity.ID) (User, error) {
	rows, err := tx.Query(ctx, userSelect+`WHERE u.id = $1`, id)
	if err != nil {
		return User{}, err
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[User])
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperr.NotFound()
	}
	return u, err
}

type newUser struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"` // vazia: a pessoa recebe um link para criá-la
	// Vazio: a pessoa recebe um workspace próprio, como no cadastro comum.
	WorkspaceID string `json:"workspaceId"`
	Role        string `json:"role"`
}

func (s service) create(ctx context.Context, actor identity.ID, in newUser) (User, error) {
	var out User
	if in.WorkspaceID != "" {
		if _, err := identity.Parse(in.WorkspaceID); err != nil {
			return out, apperr.Validation(map[string]string{"workspaceId": "Workspace não encontrado."})
		}
	}
	account := authentication.NewAccount{Name: in.Name, Email: in.Email, Password: in.Password}
	_, err := s.auth.CreateAccount(ctx, account, func(tx pgx.Tx, u authentication.User) (err error) {
		if in.WorkspaceID == "" {
			err = s.auth.CreateInitialWorkspace(ctx, tx, u)
		} else {
			err = workspace.JoinNew(ctx, tx, actor, identity.ID(in.WorkspaceID), u.ID, in.Role)
		}
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "user.created", EntityType: "user", EntityID: u.ID, IP: httpx.Info(ctx).IP}); err != nil {
			return err
		}
		out, err = getUser(ctx, tx, u.ID)
		return err
	})
	return out, err
}

// sendAccessLink serve para reenviar o primeiro acesso ou ajudar quem perdeu a senha.
func (s service) sendAccessLink(ctx context.Context, actor, id identity.ID) (User, error) {
	var out User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if out, err = lockUser(ctx, tx, id); err != nil {
			return err
		}
		if err := protect(ctx, tx, actor, out.SystemRole); err != nil {
			return err
		}
		if out.SuspendedAt != nil {
			return apperr.New(apperr.KindConflict, "ACCOUNT_SUSPENDED", "Reative a conta antes de enviar o link.")
		}
		if err := s.auth.SendAccessLink(ctx, tx, id, out.Email); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "user.access_link_sent", EntityType: "user", EntityID: id, IP: httpx.Info(ctx).IP})
	})
	return out, err
}

// Membership liga a pessoa a um workspace. O papel é alterado pelas rotas do workspace.
type Membership struct {
	ID            identity.ID `json:"id"`
	WorkspaceID   identity.ID `json:"workspaceId"`
	WorkspaceName string      `json:"workspaceName"`
	Role          string      `json:"role"`
	CreatedAt     time.Time   `json:"createdAt"`
}

type UserDetail struct {
	User
	Memberships []Membership `json:"memberships"`
}

func (s service) user(ctx context.Context, id identity.ID) (UserDetail, error) {
	var out UserDetail
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if out.User, err = getUser(ctx, tx, id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT m.id, w.id, w.name, r.code, m.created_at
			FROM workspace_members m JOIN workspaces w ON w.id = m.workspace_id JOIN roles r ON r.id = m.role_id
			WHERE m.user_id = $1 ORDER BY lower(w.name), w.id`, id)
		if err != nil {
			return err
		}
		out.Memberships, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Membership])
		return err
	})
	return out, err
}

// manage altera a conta de outra pessoa e registra a ação. A develop cuida da
// própria conta no perfil, onde a senha atual é exigida.
func (s service) manage(ctx context.Context, actor, id identity.ID, change func(tx pgx.Tx, u User) (action string, meta map[string]any, err error)) (User, error) {
	var out User
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		u, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := protect(ctx, tx, actor, u.SystemRole); err != nil {
			return err
		}
		action, meta, err := change(tx, u)
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: action, EntityType: "user", EntityID: id, IP: httpx.Info(ctx).IP, Metadata: meta}); err != nil {
			return err
		}
		out, err = getUser(ctx, tx, id)
		return err
	})
	return out, err
}

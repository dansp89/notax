// Package workspace gerencia workspaces e seus membros.
package workspace

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/validation"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/infrastructure/storage"
	"notax/api/internal/settings"
)

var (
	ruleCreate    = ratelimit.Rule{Name: "workspace-create", Limit: 20, Window: time.Hour}
	ruleAddMember = ratelimit.Rule{Name: "member-add", Limit: 20, Window: time.Hour, Setting: settings.LimitInvites}
)

type Workspace struct {
	ID            identity.ID `json:"id"`
	Name          string      `json:"name"`
	Role          string      `json:"role"`
	CreatedAt     time.Time   `json:"createdAt"`
	MemberCount   int         `json:"memberCount"`
	DocumentCount int         `json:"documentCount"`
	// ImageID muda a cada troca. Nulo quando não há imagem.
	ImageID *identity.ID `json:"imageId"`
}

const workspaceExtras = `
	(SELECT count(*) FROM workspace_members c WHERE c.workspace_id = w.id),
	(SELECT count(*) FROM fiscal_documents d WHERE d.workspace_id = w.id),
	(SELECT x.id FROM workspace_images x WHERE x.workspace_id = w.id)`

type Member struct {
	ID        identity.ID `json:"id"`
	UserID    identity.ID `json:"userId"`
	Name      string      `json:"name"`
	Email     string      `json:"email"`
	Role      string      `json:"role"`
	CreatedAt time.Time   `json:"createdAt"`
}

type Service struct {
	pool    *pgxpool.Pool
	limiter *ratelimit.Limiter
	auth    *authentication.Service
	mail    *email.Service
	files   storage.FileStorage
	appURL  string
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, auth *authentication.Service, mail *email.Service, files storage.FileStorage, appURL string) *Service {
	return &Service{pool, limiter, auth, mail, files, appURL}
}

func create(ctx context.Context, tx pgx.Tx, userID identity.ID, name, ip string) (Workspace, error) {
	w := Workspace{ID: identity.New(), Name: name, Role: authorization.RoleOwner, MemberCount: 1}
	if err := tx.QueryRow(ctx, `INSERT INTO workspaces (id, name, created_by) VALUES ($1, $2, $3) RETURNING created_at`,
		w.ID, name, userID).Scan(&w.CreatedAt); err != nil {
		return w, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO workspace_members (id, workspace_id, user_id, role_id)
		SELECT $1, $2, $3, id FROM roles WHERE code = 'owner'`, identity.New(), w.ID, userID); err != nil {
		return w, err
	}
	return w, audit.Record(ctx, tx, audit.Entry{WorkspaceID: w.ID, ActorID: userID,
		Action: "workspace.created", EntityType: "workspace", EntityID: w.ID, IP: ip})
}

// CreateInitial atende o cadastro de usuário, dentro da transação dele.
func CreateInitial(ctx context.Context, tx pgx.Tx, userID identity.ID, name, ip string) error {
	_, err := create(ctx, tx, userID, name, ip)
	return err
}

func (s *Service) Create(ctx context.Context, p authentication.Principal, name string) (Workspace, error) {
	v := validation.Errors{}
	name = v.Name("name", name)
	if err := v.Err(); err != nil {
		return Workspace{}, err
	}
	if err := s.limiter.Allow(ctx, ruleCreate, p.User.ID.String()); err != nil {
		return Workspace{}, err
	}
	var w Workspace
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		w, err = create(ctx, tx, p.User.ID, name, httpx.Info(ctx).IP)
		return err
	})
	return w, err
}

func (s *Service) List(ctx context.Context, p authentication.Principal, page httpx.Page) (httpx.List[Workspace], error) {
	rows, err := s.pool.Query(ctx, `
		SELECT w.id, w.name, r.code, w.created_at, `+workspaceExtras+`
		FROM workspaces w
		JOIN users u ON u.id = $1
		LEFT JOIN workspace_members m ON m.workspace_id = w.id AND m.user_id = u.id
		JOIN roles r ON CASE WHEN u.system_role IS NOT NULL THEN r.code = 'owner' ELSE r.id = m.role_id END
		WHERE w.id > $2::text ORDER BY w.id LIMIT $3`, p.User.ID, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Workspace]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Workspace])
	return httpx.NewList(items, page, func(w Workspace) identity.ID { return w.ID }), err
}

func (s *Service) Get(ctx context.Context, p authentication.Principal, id identity.ID) (Workspace, error) {
	role, err := authorization.Require(ctx, s.pool, p.User.ID, id, authorization.WorkspaceRead)
	if err != nil {
		return Workspace{}, err
	}
	w := Workspace{ID: id, Role: role}
	err = s.pool.QueryRow(ctx, `SELECT w.name, w.created_at, `+workspaceExtras+` FROM workspaces w WHERE w.id = $1`, id).Scan(&w.Name, &w.CreatedAt, &w.MemberCount, &w.DocumentCount, &w.ImageID)
	return w, err
}

func (s *Service) Rename(ctx context.Context, p authentication.Principal, id identity.ID, name string) (Workspace, error) {
	v := validation.Errors{}
	name = v.Name("name", name)
	w := Workspace{ID: id, Name: name}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if w.Role, err = authorization.Require(ctx, tx, p.User.ID, id, authorization.WorkspaceUpdate); err != nil {
			return err
		}
		if err := v.Err(); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE workspaces w SET name = $2, updated_at = now() WHERE w.id = $1 RETURNING w.created_at, `+workspaceExtras, id, name).Scan(&w.CreatedAt, &w.MemberCount, &w.DocumentCount, &w.ImageID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{WorkspaceID: id, ActorID: p.User.ID,
			Action: "workspace.renamed", EntityType: "workspace", EntityID: id, IP: httpx.Info(ctx).IP})
	})
	return w, err
}

const memberSelect = `
	SELECT m.id, m.user_id, u.name, u.email, r.code, m.created_at
	FROM workspace_members m JOIN users u ON u.id = m.user_id JOIN roles r ON r.id = m.role_id
	WHERE m.workspace_id = $1 `

func (s *Service) Members(ctx context.Context, p authentication.Principal, id identity.ID, page httpx.Page) (httpx.List[Member], error) {
	if _, err := authorization.Require(ctx, s.pool, p.User.ID, id, authorization.MembersRead); err != nil {
		return httpx.List[Member]{}, err
	}
	rows, err := s.pool.Query(ctx, memberSelect+`AND m.id > $2::text ORDER BY m.id LIMIT $3`, id, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Member]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
	return httpx.NewList(items, page, func(m Member) identity.ID { return m.ID }), err
}

// lock serializa alterações de membros, para que o workspace nunca fique sem proprietário.
func lock(ctx context.Context, tx pgx.Tx, id identity.ID) error {
	_, err := tx.Exec(ctx, `SELECT 1 FROM workspaces WHERE id = $1 FOR UPDATE`, id)
	return err
}

func roleID(ctx context.Context, tx pgx.Tx, code string) (identity.ID, error) {
	var id identity.ID
	err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE code = $1`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.Validation(map[string]string{"role": "Papel inválido."})
	}
	return id, err
}

func ownerOnly() error {
	return apperr.New(apperr.KindForbidden, "OWNER_REQUIRED", "Somente um proprietário pode alterar proprietários.")
}

// AddMember coloca a pessoa no workspace sem perguntar a ela. Por isso, só quem administra
// a instalação pode, a não ser que a configuração libere: os demais enviam um convite.
func (s *Service) AddMember(ctx context.Context, p authentication.Principal, id identity.ID, email, role string) (Member, error) {
	if _, err := authorization.Require(ctx, s.pool, p.User.ID, id, authorization.MembersManage); err != nil {
		return Member{}, err
	}
	direct, err := settings.Bool(ctx, s.pool, settings.WorkspaceDirectAdd)
	if err != nil {
		return Member{}, err
	}
	if !direct && p.User.SystemRole == nil {
		return Member{}, apperr.New(apperr.KindForbidden, "INVITE_REQUIRED", "Envie um convite: a pessoa entra depois de aceitar.")
	}
	return s.AddMemberNow(ctx, p, id, email, role)
}

// AddMemberNow exige e-mail confirmado: sem isso, alguém poderia cadastrar o e-mail
// de outra pessoa e receber o acesso destinado a ela.
func (s *Service) AddMemberNow(ctx context.Context, p authentication.Principal, id identity.ID, email, role string) (Member, error) {
	v := validation.Errors{}
	email = v.Email("email", email)
	var m Member
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, id); err != nil {
			return err
		}
		actor, err := authorization.Require(ctx, tx, p.User.ID, id, authorization.MembersManage)
		if err != nil {
			return err
		}
		if err := v.Err(); err != nil {
			return err
		}
		if !p.User.EmailVerified {
			return apperr.New(apperr.KindForbidden, "EMAIL_NOT_VERIFIED", "Confirme seu e-mail antes de adicionar membros.")
		}
		if role == authorization.RoleOwner && actor != authorization.RoleOwner {
			return ownerOnly()
		}
		if err := s.limiter.Allow(ctx, ruleAddMember, p.User.ID.String()); err != nil {
			return err
		}
		rid, err := roleID(ctx, tx, role)
		if err != nil {
			return err
		}
		var userID identity.ID
		var name string
		err = tx.QueryRow(ctx, `SELECT id, name FROM users WHERE email = $1 AND email_verified_at IS NOT NULL`, email).Scan(&userID, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(apperr.KindUnprocessable, "USER_NOT_AVAILABLE", "A pessoa precisa ter uma conta com e-mail confirmado.")
		}
		if err != nil {
			return err
		}
		if m, err = join(ctx, tx, id, userID, rid); err != nil {
			return err
		}
		m.Name, m.Email, m.Role = name, email, role
		if _, err := tx.Exec(ctx, `DELETE FROM workspace_invites WHERE workspace_id = $1 AND email = $2`, id, email); err != nil {
			return err
		}
		return s.auditMember(ctx, tx, p, id, m, "member.added")
	})
	return m, err
}

func (s *Service) auditMember(ctx context.Context, tx pgx.Tx, p authentication.Principal, ws identity.ID, m Member, action string) error {
	return audit.Record(ctx, tx, audit.Entry{WorkspaceID: ws, ActorID: p.User.ID, Action: action,
		EntityType: "workspace_member", EntityID: m.ID, IP: httpx.Info(ctx).IP,
		Metadata: map[string]any{"userId": m.UserID, "role": m.Role}})
}

func getMember(ctx context.Context, tx pgx.Tx, ws, id identity.ID) (Member, error) {
	rows, err := tx.Query(ctx, memberSelect+`AND m.id = $2`, ws, id)
	if err != nil {
		return Member{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Member])
	if errors.Is(err, pgx.ErrNoRows) {
		return m, apperr.NotFound()
	}
	return m, err
}

func requireOtherOwner(ctx context.Context, tx pgx.Tx, ws, except identity.ID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM workspace_members m JOIN roles r ON r.id = m.role_id
		WHERE m.workspace_id = $1 AND r.code = 'owner' AND m.id <> $2)`, ws, except).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.New(apperr.KindConflict, "LAST_OWNER", "O workspace precisa ter pelo menos um proprietário.")
	}
	return nil
}

func (s *Service) ChangeRole(ctx context.Context, p authentication.Principal, ws, memberID identity.ID, role string) (Member, error) {
	var m Member
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, ws); err != nil {
			return err
		}
		actor, err := authorization.Require(ctx, tx, p.User.ID, ws, authorization.MembersManage)
		if err != nil {
			return err
		}
		if m, err = getMember(ctx, tx, ws, memberID); err != nil {
			return err
		}
		rid, err := roleID(ctx, tx, role)
		if err != nil {
			return err
		}
		if m.Role == role {
			return nil
		}
		if (m.Role == authorization.RoleOwner || role == authorization.RoleOwner) && actor != authorization.RoleOwner {
			return ownerOnly()
		}
		if m.Role == authorization.RoleOwner {
			if err := requireOtherOwner(ctx, tx, ws, m.ID); err != nil {
				return err
			}
		}
		m.Role = role
		if _, err := tx.Exec(ctx, `UPDATE workspace_members SET role_id = $3, updated_at = now() WHERE id = $2 AND workspace_id = $1`, ws, m.ID, rid); err != nil {
			return err
		}
		return s.auditMember(ctx, tx, p, ws, m, "member.role_changed")
	})
	return m, err
}

// RemoveMember também permite que qualquer membro saia por conta própria.
func (s *Service) RemoveMember(ctx context.Context, p authentication.Principal, ws, memberID identity.ID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, ws); err != nil {
			return err
		}
		actor, err := authorization.Require(ctx, tx, p.User.ID, ws, authorization.WorkspaceRead)
		if err != nil {
			return err
		}
		m, err := getMember(ctx, tx, ws, memberID)
		if err != nil {
			return err
		}
		if m.UserID != p.User.ID {
			if _, err := authorization.Require(ctx, tx, p.User.ID, ws, authorization.MembersManage); err != nil {
				return err
			}
			if m.Role == authorization.RoleOwner && actor != authorization.RoleOwner {
				return ownerOnly()
			}
		}
		if m.Role == authorization.RoleOwner {
			if err := requireOtherOwner(ctx, tx, ws, m.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workspace_members WHERE id = $2 AND workspace_id = $1`, ws, m.ID); err != nil {
			return err
		}
		// Os links que a pessoa criou para o contador saem junto com ela.
		if err := RevokeShares(ctx, tx, p.User.ID, m.UserID, ws); err != nil {
			return err
		}
		return s.auditMember(ctx, tx, p, ws, m, "member.removed")
	})
}

// RevokeShares encerra os links do contador criados por uma pessoa em um workspace, ou em
// todos quando ws é vazio.
func RevokeShares(ctx context.Context, tx pgx.Tx, actor, creator, ws identity.ID) error {
	_, err := tx.Exec(ctx, `
		UPDATE share_links SET revoked_at = now(), revoked_by = $1, token_sealed = NULL
		WHERE created_by = $2 AND ($3::text = '' OR workspace_id = $3) AND revoked_at IS NULL AND expires_at > now()`, actor, creator, ws.String())
	return err
}

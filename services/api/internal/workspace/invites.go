package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/settings"
)

const jobInvite = "workspace.invite_email"

var (
	ruleInviteTarget = ratelimit.Rule{Name: "invite-target", Limit: 3, Window: 15 * time.Minute}
	ruleInviteToken  = ratelimit.Rule{Name: "invite-token", Limit: 30, Window: 15 * time.Minute}
)

type Invite struct {
	ID        identity.ID `json:"id"`
	Email     string      `json:"email"`
	Role      string      `json:"role"`
	InvitedBy string      `json:"invitedBy"`
	CreatedAt time.Time   `json:"createdAt"`
	ExpiresAt *time.Time  `json:"expiresAt"` // nulo até o e-mail ser enviado
}

const inviteSelect = `
	SELECT i.id, i.email, r.code, u.name, i.created_at, i.expires_at
	FROM workspace_invites i JOIN roles r ON r.id = i.role_id JOIN users u ON u.id = i.invited_by
	WHERE i.workspace_id = $1 `

type invitePayload struct {
	InviteID identity.ID `json:"inviteId"`
}

func (s *Service) Invites(ctx context.Context, p authentication.Principal, ws identity.ID, page httpx.Page) (httpx.List[Invite], error) {
	if _, err := authorization.Require(ctx, s.pool, p.User.ID, ws, authorization.MembersManage); err != nil {
		return httpx.List[Invite]{}, err
	}
	rows, err := s.pool.Query(ctx, inviteSelect+`AND ($2::text = '' OR i.id < $2::text) ORDER BY i.id DESC LIMIT $3`, ws, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Invite]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Invite])
	return httpx.NewList(items, page, func(i Invite) identity.ID { return i.ID }), err
}

// Invite chama alguém para o workspace, com ou sem conta. Repetir o convite troca o papel e envia
// outro link; o anterior deixa de valer.
func (s *Service) Invite(ctx context.Context, p authentication.Principal, ws identity.ID, email, role string) (Invite, error) {
	v := validation.Errors{}
	email = v.Email("email", email)
	var out Invite
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, ws); err != nil {
			return err
		}
		actor, err := authorization.Require(ctx, tx, p.User.ID, ws, authorization.MembersManage)
		if err != nil {
			return err
		}
		if err := v.Err(); err != nil {
			return err
		}
		if !p.User.EmailVerified {
			return apperr.New(apperr.KindForbidden, "EMAIL_NOT_VERIFIED", "Confirme seu e-mail antes de adicionar membros.")
		}
		rid, err := roleID(ctx, tx, role)
		if err != nil {
			return err
		}
		before, err := inviteBy(ctx, tx, ws, "email", email)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if (role == authorization.RoleOwner || before.Role == authorization.RoleOwner) && actor != authorization.RoleOwner {
			return ownerOnly()
		}
		if err := s.limiter.Allow(ctx, ruleAddMember, p.User.ID.String()); err != nil {
			return err
		}
		if err := s.limiter.Allow(ctx, ruleInviteTarget, email); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.email = $1 AND m.workspace_id = $2)`, email, ws).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return apperr.New(apperr.KindConflict, "ALREADY_MEMBER", "Esta pessoa já é membro do workspace.")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_invites (id, workspace_id, email, role_id, invited_by) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (workspace_id, email) DO UPDATE
			SET role_id = excluded.role_id, invited_by = excluded.invited_by, token_hash = NULL, expires_at = NULL, created_at = now()`,
			identity.New(), ws, email, rid, p.User.ID); err != nil {
			return err
		}
		if out, err = inviteBy(ctx, tx, ws, "email", email); err != nil {
			return err
		}
		if err := jobs.Enqueue(ctx, tx, jobInvite, invitePayload{out.ID}); err != nil {
			return err
		}
		return s.auditInvite(ctx, tx, p.User.ID, ws, out, "member.invited")
	})
	return out, err
}

// inviteBy busca por uma coluna fixa, escolhida no código: "id" ou "email".
func inviteBy(ctx context.Context, tx pgx.Tx, ws identity.ID, column, value string) (Invite, error) {
	rows, err := tx.Query(ctx, inviteSelect+`AND i.`+column+` = $2`, ws, value)
	if err != nil {
		return Invite{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Invite])
}

func (s *Service) CancelInvite(ctx context.Context, p authentication.Principal, ws, id identity.ID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, ws); err != nil {
			return err
		}
		actor, err := authorization.Require(ctx, tx, p.User.ID, ws, authorization.MembersManage)
		if err != nil {
			return err
		}
		inv, err := inviteBy(ctx, tx, ws, "id", id.String())
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if inv.Role == authorization.RoleOwner && actor != authorization.RoleOwner {
			return ownerOnly()
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workspace_invites WHERE id = $1`, id); err != nil {
			return err
		}
		return s.auditInvite(ctx, tx, p.User.ID, ws, inv, "member.invite_canceled")
	})
}

func (s *Service) auditInvite(ctx context.Context, tx pgx.Tx, actor, ws identity.ID, i Invite, action string) error {
	return audit.Record(ctx, tx, audit.Entry{WorkspaceID: ws, ActorID: actor, Action: action,
		EntityType: "workspace_invite", EntityID: i.ID, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"role": i.Role}})
}

// JobHandlers gera o segredo somente no envio, para que ele nunca fique na fila.
func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{jobInvite: func(ctx context.Context, raw json.RawMessage) error {
		var p invitePayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		ttl, err := settings.Duration(ctx, s.pool, settings.InviteDays, 24*time.Hour)
		if err != nil {
			return err
		}
		token, hash, err := secret.New()
		if err != nil {
			return err
		}
		var to, name, inviter string
		err = s.pool.QueryRow(ctx, `
			UPDATE workspace_invites i SET token_hash = $2, expires_at = now() + $3::interval
			FROM workspaces w, users u WHERE i.id = $1 AND w.id = i.workspace_id AND u.id = i.invited_by
			RETURNING i.email, w.name, u.name`, p.InviteID, hash, ttl).Scan(&to, &name, &inviter)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // cancelado antes do envio
		}
		if err != nil {
			return err
		}
		return s.mail.Send(ctx, to, email.Invite, email.Vars{"convidador": mailName(inviter, "Uma pessoa"), "workspace": mailName(name, "sem nome"), "link": s.appURL + "/convite#token=" + token})
	}}
}

// O convite vai a quem não conhece a instalação: um endereço ou telefone no lugar do
// nome serviria a golpes, enviados em nome dela. A lista é do que pode aparecer: letras
// latinas, até seis algarismos e a pontuação comum de nomes, com o ponto só no fim das
// palavras.
func mailName(name, fallback string) string {
	runes := []rune(strings.NewReplacer("S/A", "SA", "s/a", "sa").Replace(name))
	digits := 0
	for i, r := range runes {
		switch {
		case r == ' ', strings.ContainsRune("'’&,()-–", r):
		case r == '.':
			if i+1 < len(runes) && runes[i+1] != ' ' {
				return fallback
			}
		case r >= '0' && r <= '9':
			digits++
		case r >= 0xFF00 || !unicode.Is(unicode.Latin, r): // inclui as letras de largura dupla
			return fallback
		}
	}
	if len(runes) > 80 || digits > 6 || strings.Contains(strings.ToLower(name), "www") {
		return fallback
	}
	return name
}

type OpenedInvite struct {
	WorkspaceName string `json:"workspaceName"`
	InvitedBy     string `json:"invitedBy"`
	Email         string `json:"email"`
	Role          string `json:"role"`
	HasAccount    bool   `json:"hasAccount"`

	id, workspaceID, inviterID, roleID identity.ID
}

func invalidInvite() error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_INVITE", "Este convite é inválido, expirou ou foi cancelado. Peça outro a quem convidou você.")
}

// findInvite também confere se quem convidou ainda poderia fazê-lo.
func findInvite(ctx context.Context, q database.Querier, token string) (OpenedInvite, error) {
	var o OpenedInvite
	err := q.QueryRow(ctx, `
		SELECT w.name, u.name, i.email, r.code, EXISTS (SELECT 1 FROM users x WHERE x.email = i.email AND x.email_verified_at IS NOT NULL),
		       i.id, i.workspace_id, i.invited_by, i.role_id
		FROM workspace_invites i JOIN workspaces w ON w.id = i.workspace_id JOIN users u ON u.id = i.invited_by JOIN roles r ON r.id = i.role_id
		WHERE i.token_hash = $1 AND i.expires_at > now() AND u.suspended_at IS NULL`, secret.Hash(token)).
		Scan(&o.WorkspaceName, &o.InvitedBy, &o.Email, &o.Role, &o.HasAccount, &o.id, &o.workspaceID, &o.inviterID, &o.roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, invalidInvite()
	}
	if err != nil {
		return o, err
	}
	actor, err := authorization.Require(ctx, q, o.inviterID, o.workspaceID, authorization.MembersManage)
	var denied *apperr.Error
	if errors.As(err, &denied) || (err == nil && o.Role == authorization.RoleOwner && actor != authorization.RoleOwner) {
		return o, invalidInvite()
	}
	return o, err
}

func (s *Service) OpenInvite(ctx context.Context, token string) (OpenedInvite, error) {
	if err := s.limiter.Allow(ctx, ruleInviteToken, httpx.Info(ctx).Network()); err != nil {
		return OpenedInvite{}, err
	}
	return findInvite(ctx, s.pool, token)
}

type AcceptInput struct {
	Token      string `json:"token"`
	Name       string `json:"name"`
	Password   string `json:"password"`
	ClientType string `json:"clientType"`
}

// AcceptInvite cria a conta quando ela não existe, mesmo com o cadastro público
// desligado. Quem já tem conta entra no workspace e depois usa a própria senha:
// nesse caso, a sessão devolvida é nula.
func (s *Service) AcceptInvite(ctx context.Context, in AcceptInput) (*authentication.Issued, error) {
	opened, err := s.OpenInvite(ctx, in.Token)
	if err != nil {
		return nil, err
	}
	var claim authentication.Claim
	if !opened.HasAccount {
		if claim, err = authentication.NewClaim(ctx, opened.Email, in.Name, in.Password, in.ClientType); err != nil {
			return nil, err
		}
	}
	var out *authentication.Issued
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, opened.workspaceID); err != nil {
			return err
		}
		// Refeito com o workspace bloqueado: o convite pode ter sido usado ou cancelado.
		inv, err := findInvite(ctx, tx, in.Token)
		if err != nil {
			return err
		}
		var u authentication.User
		if opened.HasAccount {
			if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND email_verified_at IS NOT NULL`, inv.Email).Scan(&u.ID); errors.Is(err, pgx.ErrNoRows) {
				return invalidInvite()
			} else if err != nil {
				return err
			}
		} else if u, err = s.auth.Claim(ctx, tx, claim); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM workspace_invites WHERE id = $1`, inv.id); err != nil {
			return err
		}
		m, err := join(ctx, tx, inv.workspaceID, u.ID, inv.roleID)
		if err != nil {
			return err
		}
		m.Role = inv.Role
		if err := s.auditMember(ctx, tx, authentication.Principal{User: u}, inv.workspaceID, m, "member.joined"); err != nil {
			return err
		}
		if opened.HasAccount {
			return nil
		}
		issued, err := s.auth.Issue(ctx, tx, u, claim.ClientType)
		out = &issued
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func join(ctx context.Context, tx pgx.Tx, ws, userID, role identity.ID) (Member, error) {
	m := Member{ID: identity.New(), UserID: userID}
	err := tx.QueryRow(ctx, `INSERT INTO workspace_members (id, workspace_id, user_id, role_id) VALUES ($1, $2, $3, $4) RETURNING created_at`,
		m.ID, ws, userID, role).Scan(&m.CreatedAt)
	if database.IsUniqueViolation(err, "workspace_members_workspace_id_user_id_key") {
		return m, apperr.New(apperr.KindConflict, "ALREADY_MEMBER", "Esta pessoa já é membro do workspace.")
	}
	return m, err
}

// JoinNew coloca uma conta recém-criada em um workspace. Quem chama já conferiu a permissão.
func JoinNew(ctx context.Context, tx pgx.Tx, actor, ws, userID identity.ID, role string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1)`, ws).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return apperr.Validation(map[string]string{"workspaceId": "Workspace não encontrado."})
	}
	rid, err := roleID(ctx, tx, role)
	if err != nil {
		return err
	}
	m, err := join(ctx, tx, ws, userID, rid)
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{WorkspaceID: ws, ActorID: actor, Action: "member.added",
		EntityType: "workspace_member", EntityID: m.ID, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"userId": userID, "role": role}})
}

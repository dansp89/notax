package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/settings"
)

const jobAccountAccess = "auth.account_access_email"

type NewAccount struct {
	Name  string
	Email string
	// Vazia: a pessoa cria a própria senha pelo link enviado ao e-mail dela.
	Password string
}

// CreateAccount atende o cadastro feito por quem administra a instalação, que
// responde pelo e-mail informado quando já define a senha. A função join roda na
// mesma transação e define os workspaces da pessoa.
func (s *Service) CreateAccount(ctx context.Context, in NewAccount, join func(tx pgx.Tx, u User) error) (User, error) {
	v := validation.Errors{}
	in.Name = v.Name("name", in.Name)
	in.Email = v.Email("email", in.Email)
	if in.Password != "" {
		v.Password("password", in.Password)
	}
	if err := v.Err(); err != nil {
		return User{}, err
	}
	u := User{ID: identity.New(), Name: in.Name, Email: in.Email, EmailVerified: in.Password != ""}
	if !u.EmailVerified {
		// Uma senha que ninguém conhece: a conta só abre depois do link.
		random, _, err := secret.New()
		if err != nil {
			return u, err
		}
		in.Password = random
	}
	hash, err := hashPassword(ctx, in.Password)
	if err != nil {
		return u, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO users (id, name, email, password_hash, email_verified_at)
			VALUES ($1, $2, $3, $4, CASE WHEN $5 THEN now() END) RETURNING created_at`,
			u.ID, u.Name, u.Email, hash, u.EmailVerified).Scan(&u.CreatedAt)
		if database.IsUniqueViolation(err, "users_email_key") {
			return emailTaken()
		}
		if err != nil {
			return err
		}
		if !u.EmailVerified {
			if err := jobs.Enqueue(ctx, tx, jobAccountAccess, userPayload{u.ID}); err != nil {
				return err
			}
		}
		if err := audit.SecurityEvent(ctx, tx, u.ID, "account_created_by_admin", httpx.Info(ctx).IP); err != nil {
			return err
		}
		return join(tx, u)
	})
	return u, err
}

// CreateInitialWorkspace dá à conta um workspace próprio, como no cadastro comum.
func (s *Service) CreateInitialWorkspace(ctx context.Context, tx pgx.Tx, u User) error {
	return s.createWorkspace(ctx, tx, u.ID, initialWorkspaceName(u.Name), httpx.Info(ctx).IP)
}

// SendAccessLink envia um link para a pessoa criar a senha.
func (s *Service) SendAccessLink(ctx context.Context, tx pgx.Tx, id identity.ID, email string) error {
	if err := s.limiter.Allow(ctx, ruleEmailTarget, "access|"+email); err != nil {
		return err
	}
	return jobs.Enqueue(ctx, tx, jobAccountAccess, userPayload{id})
}

func (s *Service) sendAccountAccess(ctx context.Context, raw json.RawMessage) error {
	var p userPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	var email string
	err := s.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 AND suspended_at IS NULL`, p.UserID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ttl, err := settings.Duration(ctx, s.pool, settings.InviteDays, 24*time.Hour)
	if err != nil {
		return err
	}
	token, err := s.createTokenFor(ctx, p.UserID, purposeReset, ttl, "")
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, email, "Seu acesso ao NotaX", fmt.Sprintf(
		"Há uma conta do NotaX para este e-mail.\n\nAbra o link para criar a sua senha:\n%s/redefinir-senha#token=%s\n\nSe não esperava esta mensagem, ignore-a.\n", s.appURL, token))
}

// Claim entrega a conta deste e-mail a quem comprovou controlá-lo. Uma conta sem
// e-mail confirmado pode ter sido aberta por outra pessoa: a senha é trocada e as
// sessões dela são encerradas.
func (s *Service) Claim(ctx context.Context, tx pgx.Tx, in Claim) (User, error) {
	var u User
	err := tx.QueryRow(ctx, `
		INSERT INTO users AS u (id, name, email, password_hash, email_verified_at) VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (email) DO UPDATE SET name = excluded.name, password_hash = excluded.password_hash, email_verified_at = now(), updated_at = now()
		WHERE u.email_verified_at IS NULL AND u.suspended_at IS NULL AND u.system_role IS NULL
		RETURNING `+userColumns, identity.New(), in.Name, in.Email, in.hash).Scan(u.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperr.New(apperr.KindConflict, "ACCOUNT_UNAVAILABLE", "Não foi possível usar a conta deste e-mail. Fale com quem administra a instalação.")
	}
	if err != nil {
		return u, err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, u.ID); err != nil {
		return u, err
	}
	if err := revokeTokens(ctx, tx, u.ID); err != nil {
		return u, err
	}
	return u, audit.SecurityEvent(ctx, tx, u.ID, "account_claimed", httpx.Info(ctx).IP)
}

// Claim guarda os dados já validados de quem está criando a conta.
type Claim struct {
	Name       string
	Email      string
	ClientType string
	hash       string
}

func NewClaim(ctx context.Context, email, name, password, client string) (Claim, error) {
	v := validation.Errors{}
	c := Claim{Name: v.Name("name", name), Email: email, ClientType: clientType(v, client)}
	v.Password("password", password)
	if err := v.Err(); err != nil {
		return c, err
	}
	var err error
	c.hash, err = hashPassword(ctx, password)
	return c, err
}

// Issue abre uma sessão para uma conta já autenticada por outro meio.
func (s *Service) Issue(ctx context.Context, tx pgx.Tx, u User, client string) (Issued, error) {
	return s.issue(ctx, tx, u, client)
}

// AdminUpdate é a correção de uma conta por quem administra a instalação.
type AdminUpdate struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// UpdateAccount troca nome e e-mail. O endereço antigo é avisado, e os links já
// enviados a ele deixam de valer.
func (s *Service) UpdateAccount(ctx context.Context, tx pgx.Tx, id identity.ID, in AdminUpdate) (emailChanged bool, err error) {
	v := validation.Errors{}
	in.Name = v.Name("name", in.Name)
	in.Email = v.Email("email", in.Email)
	if err := v.Err(); err != nil {
		return false, err
	}
	var old string
	if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&old); err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE users SET name = $2, email = $3, updated_at = now() WHERE id = $1`, id, in.Name, in.Email)
	if database.IsUniqueViolation(err, "users_email_key") {
		return false, emailTaken()
	}
	if err != nil || old == in.Email {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, id); err != nil {
		return false, err
	}
	if err := jobs.Enqueue(ctx, tx, jobSecurityNotice, noticePayload{old, noticeEmail}); err != nil {
		return false, err
	}
	return true, audit.SecurityEvent(ctx, tx, id, "email_changed_by_admin", httpx.Info(ctx).IP)
}

// SetPassword define a senha de outra pessoa e encerra todas as sessões dela. Quem
// administra a instalação responde pelo e-mail, que passa a valer como confirmado.
func (s *Service) SetPassword(ctx context.Context, tx pgx.Tx, id identity.ID, email, password string) error {
	v := validation.Errors{}
	v.Password("password", password)
	if err := v.Err(); err != nil {
		return err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, email_verified_at = COALESCE(email_verified_at, now()), updated_at = now() WHERE id = $1`, id, hash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
		return err
	}
	if err := revokeTokens(ctx, tx, id); err != nil {
		return err
	}
	if err := jobs.Enqueue(ctx, tx, jobSecurityNotice, noticePayload{email, noticePassword}); err != nil {
		return err
	}
	return audit.SecurityEvent(ctx, tx, id, "password_set_by_admin", httpx.Info(ctx).IP)
}

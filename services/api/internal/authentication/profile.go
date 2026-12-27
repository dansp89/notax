package authentication

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/infrastructure/photo"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/settings"
)

const (
	jobEmailChange    = "auth.email_change_email"
	jobSecurityNotice = "auth.security_notice_email"

	purposeEmailChange = "email_change"

	noticePassword = "password_changed"
	noticeEmail    = "email_changed"
)

var (
	// Vale para qualquer pedido de senha dentro da conta: uma sessão roubada não
	// pode servir para descobrir a senha.
	rulePasswordCheck = ratelimit.Rule{Name: "password-check", Limit: 10, Window: 15 * time.Minute}
	ruleAvatar        = ratelimit.Rule{Name: "avatar", Limit: 30, Window: time.Hour}
)

func (s *Service) UpdateName(ctx context.Context, p Principal, name string) (User, error) {
	v := validation.Errors{}
	name = v.Name("name", name)
	if err := v.Err(); err != nil {
		return User{}, err
	}
	_, err := s.pool.Exec(ctx, `UPDATE users SET name = $2, updated_at = now() WHERE id = $1`, p.User.ID, name)
	p.User.Name = name
	return p.User, err
}

// checkPassword confere a senha atual e devolve o hash conferido.
func (s *Service) checkPassword(ctx context.Context, userID identity.ID, field, password string) (string, error) {
	if password == "" || len(password) > 256 {
		return "", apperr.Validation(map[string]string{field: "Informe a sua senha atual."})
	}
	if err := s.limiter.Allow(ctx, rulePasswordCheck, userID.String()); err != nil {
		return "", err
	}
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&hash); err != nil {
		return "", err
	}
	ok, err := verifyPassword(ctx, password, hash)
	if err != nil {
		return "", err
	}
	if !ok {
		if err := audit.SecurityEvent(ctx, s.pool, userID, "password_check_failed", httpx.Info(ctx).IP); err != nil {
			return "", err
		}
		return "", apperr.Validation(map[string]string{field: "Senha atual incorreta."})
	}
	return hash, nil
}

// ChangePassword mantém a sessão usada na troca e encerra todas as outras.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, password string) error {
	v := validation.Errors{}
	v.Password("password", password)
	if len(v) == 0 && password == current {
		v["password"] = "Use uma senha diferente da atual."
	}
	if err := v.Err(); err != nil {
		return err
	}
	checked, err := s.checkPassword(ctx, p.User.ID, "currentPassword", current)
	if err != nil {
		return err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// A condição impede desfazer uma troca feita depois da conferência.
		tag, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1 AND password_hash = $3`, p.User.ID, hash, checked)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.Validation(map[string]string{"currentPassword": "Senha atual incorreta."})
		}
		if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL`, p.User.ID, p.SessionID); err != nil {
			return err
		}
		if err := revokeTokens(ctx, tx, p.User.ID); err != nil {
			return err
		}
		if err := jobs.Enqueue(ctx, tx, jobSecurityNotice, noticePayload{p.User.Email, noticePassword}); err != nil {
			return err
		}
		return audit.SecurityEvent(ctx, tx, p.User.ID, "password_changed", httpx.Info(ctx).IP)
	})
}

// revokeTokens invalida links capazes de trocar a senha ou o e-mail.
func revokeTokens(ctx context.Context, tx pgx.Tx, userID identity.ID) error {
	_, err := tx.Exec(ctx, `UPDATE user_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL AND purpose IN ($2, $3)`,
		userID, purposeReset, purposeEmailChange)
	return err
}

type emailChangePayload struct {
	UserID identity.ID `json:"userId"`
	Email  string      `json:"email"`
	// Account muda com a senha e o e-mail: o pedido feito antes da troca não vale mais.
	Account []byte `json:"account"`
}

var errStaleRequest = errors.New("a conta mudou depois do pedido")

func accountState(passwordHash, email string) []byte { return secret.Hash(passwordHash + "|" + email) }

type noticePayload struct {
	Email  string `json:"email"`
	Notice string `json:"notice"`
}

func emailTaken() error {
	return apperr.New(apperr.KindConflict, "EMAIL_ALREADY_REGISTERED", "Já existe uma conta com este e-mail.")
}

// RequestEmailChange só envia o link: o e-mail da conta muda quando ele é aberto.
func (s *Service) RequestEmailChange(ctx context.Context, p Principal, email, password string) error {
	v := validation.Errors{}
	email = v.Email("email", email)
	if len(v) == 0 && email == p.User.Email {
		v["email"] = "Este já é o e-mail da sua conta."
	}
	if err := v.Err(); err != nil {
		return err
	}
	checked, err := s.checkPassword(ctx, p.User.ID, "password", password)
	if err != nil {
		return err
	}
	if err := s.limiter.Allow(ctx, ruleEmailTarget, "change|"+email); err != nil {
		return err
	}
	var taken bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`, email).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return emailTaken()
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := jobs.Enqueue(ctx, tx, jobEmailChange, emailChangePayload{p.User.ID, email, accountState(checked, p.User.Email)}); err != nil {
			return err
		}
		return audit.SecurityEvent(ctx, tx, p.User.ID, "email_change_requested", httpx.Info(ctx).IP)
	})
}

// ConfirmEmailChange encerra as outras sessões; a que abriu o link, se for da conta, continua.
func (s *Service) ConfirmEmailChange(ctx context.Context, p Principal, token string) error {
	info := httpx.Info(ctx)
	if err := s.limiter.Allow(ctx, ruleTokenIP, info.Network()); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := consumeToken(ctx, tx, token, purposeEmailChange)
		if err != nil {
			return err
		}
		var old string
		if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&old); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE users SET email_verified_at = now(), updated_at = now(),
			       email = (SELECT new_email FROM user_tokens WHERE token_hash = $2)
			WHERE id = $1`, userID, secret.Hash(token))
		if database.IsUniqueViolation(err, "users_email_key") {
			return emailTaken()
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND id::text <> $2 AND revoked_at IS NULL`, userID, p.SessionID.String()); err != nil {
			return err
		}
		if err := revokeTokens(ctx, tx, userID); err != nil {
			return err
		}
		if err := jobs.Enqueue(ctx, tx, jobSecurityNotice, noticePayload{old, noticeEmail}); err != nil {
			return err
		}
		return audit.SecurityEvent(ctx, tx, userID, "email_changed", info.IP)
	})
}

func (s *Service) SetAvatar(ctx context.Context, p Principal, raw []byte) (User, error) {
	if err := s.limiter.Allow(ctx, ruleAvatar, p.User.ID.String()); err != nil {
		return User{}, err
	}
	content, err := photo.Normalize(raw)
	if err != nil {
		return User{}, err
	}
	id := identity.New()
	_, err = s.pool.Exec(ctx, `
		INSERT INTO user_avatars (id, user_id, content) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET id = excluded.id, content = excluded.content, created_at = now()`, id, p.User.ID, content)
	p.User.AvatarID = &id
	return p.User, err
}

func (s *Service) Avatar(ctx context.Context, p Principal) (content []byte, err error) {
	err = s.pool.QueryRow(ctx, `SELECT content FROM user_avatars WHERE user_id = $1`, p.User.ID).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound()
	}
	return content, err
}

func (s *Service) RemoveAvatar(ctx context.Context, p Principal) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM user_avatars WHERE user_id = $1`, p.User.ID)
	return err
}

func (s *Service) sendEmailChange(ctx context.Context, raw json.RawMessage) error {
	var p emailChangePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	ttl, err := settings.Duration(ctx, s.pool, settings.EmailVerificationMinutes, time.Minute)
	if err != nil {
		return err
	}
	token, err := s.createTokenFor(ctx, p.UserID, purposeEmailChange, ttl, p.Email, func(tx pgx.Tx) error {
		var hash, current string
		if err := tx.QueryRow(ctx, `SELECT password_hash, email FROM users WHERE id = $1`, p.UserID).Scan(&hash, &current); err != nil {
			return err
		}
		if !bytes.Equal(accountState(hash, current), p.Account) {
			return errStaleRequest
		}
		return nil
	})
	if errors.Is(err, errStaleRequest) || errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, p.Email, email.EmailChange, email.Vars{"link": s.appURL + "/confirmar-novo-email#token=" + token})
}

func (s *Service) sendSecurityNotice(ctx context.Context, raw json.RawMessage) error {
	var p noticePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if p.Notice == noticeEmail {
		return s.mail.Send(ctx, p.Email, email.EmailChanged, nil)
	}
	return s.mail.Send(ctx, p.Email, email.PasswordChanged, email.Vars{"link": s.appURL + "/recuperar-acesso"})
}

package sharing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/settings"
)

// Access é o alcance de uma sessão do portal: um único pacote.
type Access struct {
	SessionID, ShareID, WorkspaceID, PackageID identity.ID
	Authenticated                              bool
	ExpiresAt                                  time.Time // validade do link
}

func errInvalidLink() error {
	return apperr.New(apperr.KindUnprocessable, "SHARE_INVALID", "Este link é inválido, expirou ou foi revogado. Peça um novo a quem o enviou.")
}

func errLimit() error {
	return apperr.New(apperr.KindUnprocessable, "SHARE_LIMIT_REACHED", "Este link atingiu o limite de acessos. Peça um novo a quem o enviou.")
}

func record(ctx context.Context, q database.Querier, ws, share identity.ID, action string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	info := httpx.Info(ctx)
	_, err := q.Exec(ctx, `INSERT INTO share_access_logs (id, workspace_id, share_id, action, details, ip, user_agent) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		identity.New(), ws, share, action, details, info.IP, info.UserAgent)
	return err
}

// Opened é o resultado de trocar o segredo do link por uma sessão.
type Opened struct {
	Authenticated bool   `json:"authenticated"`
	Recipient     string `json:"recipient"` // e-mail parcialmente oculto
	token         string
	expires       time.Time
}

// OpenLink troca o segredo por uma sessão pendente, que só permite pedir e
// informar o código.
func (s *Service) OpenLink(ctx context.Context, token, current string) (Opened, error) {
	if err := s.limiter.Allow(ctx, ruleOpenIP, httpx.Info(ctx).IP); err != nil {
		return Opened{}, err
	}
	maxFailed, err := settings.Int(ctx, s.pool, settings.ShareMaxFailedCodes)
	if err != nil {
		return Opened{}, err
	}
	var id, ws identity.ID
	var email string
	var full bool
	err = s.pool.QueryRow(ctx, `
		SELECT id, workspace_id, recipient_email, access_count >= max_accesses FROM share_links
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now() AND failed_attempts < $2`, secret.Hash(token), maxFailed).Scan(&id, &ws, &email, &full)
	if errors.Is(err, pgx.ErrNoRows) {
		return Opened{}, errInvalidLink()
	}
	if err != nil {
		return Opened{}, err
	}
	out := Opened{Recipient: maskEmail(email)}
	// Reabrir o link com a sessão ativa não pede outro código nem conta outro acesso.
	if current != "" {
		if a, err := s.session(ctx, current); err == nil && a.Authenticated && a.ShareID == id {
			out.Authenticated = true
			return out, nil
		}
	}
	if full {
		return Opened{}, errLimit()
	}
	var hash []byte
	if out.token, hash, err = secret.New(); err != nil {
		return Opened{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO share_sessions (id, share_id, token_hash, idle_expires_at, absolute_expires_at)
			VALUES ($1, $2, $3, now() + $4::interval, now() + $4::interval) RETURNING absolute_expires_at`, identity.New(), id, hash, pendingTTL).Scan(&out.expires); err != nil {
			return err
		}
		return record(ctx, tx, ws, id, "link_opened", nil)
	})
	return out, err
}

// session valida o cookie sempre no PostgreSQL: a revogação vale na hora.
func (s *Service) session(ctx context.Context, token string) (Access, error) {
	var a Access
	var stale bool
	err := s.pool.QueryRow(ctx, `
		SELECT s.id, l.id, l.workspace_id, l.package_id, s.authenticated_at IS NOT NULL, l.expires_at, s.last_seen_at < now() - interval '1 minute'
		FROM share_sessions s JOIN share_links l ON l.id = s.share_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.idle_expires_at > now() AND s.absolute_expires_at > now()
		  AND l.revoked_at IS NULL AND l.expires_at > now()`, secret.Hash(token)).
		Scan(&a.SessionID, &a.ShareID, &a.WorkspaceID, &a.PackageID, &a.Authenticated, &a.ExpiresAt, &stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, apperr.New(apperr.KindUnauthenticated, "SHARE_UNAUTHENTICATED", "Seu acesso terminou. Abra novamente o link recebido.")
	}
	if err != nil {
		return a, err
	}
	if stale && a.Authenticated {
		idle, err := settings.Duration(ctx, s.pool, settings.ShareSessionIdleMinutes, time.Minute)
		if err != nil {
			return a, err
		}
		if _, err := s.pool.Exec(ctx, `UPDATE share_sessions SET last_seen_at = now(), idle_expires_at = LEAST(now() + $2::interval, absolute_expires_at) WHERE id = $1`, a.SessionID, idle); err != nil {
			return a, err
		}
	}
	return a, nil
}

type CodeSent struct {
	ResendAfterSeconds int `json:"resendAfterSeconds"`
	ValidForMinutes    int `json:"validForMinutes"`
}

// RequestCode agenda o envio. O código nasce no envio e nunca fica na fila.
func (s *Service) RequestCode(ctx context.Context, a Access) (CodeSent, error) {
	var out CodeSent
	var err error
	if out.ResendAfterSeconds, err = settings.Int(ctx, s.pool, settings.ShareOTPResendSeconds); err != nil {
		return out, err
	}
	if out.ValidForMinutes, err = settings.Int(ctx, s.pool, settings.ShareOTPMinutes); err != nil {
		return out, err
	}
	interval := time.Duration(out.ResendAfterSeconds) * time.Second
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var wait time.Duration
		if err := tx.QueryRow(ctx, `SELECT GREATEST(COALESCE(otp_requested_at, '-infinity') + $2::interval - now(), interval '0') FROM share_links WHERE id = $1 FOR UPDATE`, a.ShareID, interval).Scan(&wait); err != nil {
			return err
		}
		if wait > 0 {
			e := apperr.New(apperr.KindRateLimited, "CODE_RECENTLY_SENT", "Um código acabou de ser enviado. Aguarde um pouco para pedir outro.")
			e.RetryAfter = wait
			return e
		}
		if err := s.limiter.Allow(ctx, ruleCode, a.ShareID.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE share_links SET otp_requested_at = now() WHERE id = $1`, a.ShareID); err != nil {
			return err
		}
		if err := jobs.Enqueue(ctx, tx, jobCode, codePayload{a.ShareID}); err != nil {
			return err
		}
		return record(ctx, tx, a.WorkspaceID, a.ShareID, "code_requested", nil)
	})
	return out, err
}

type codePayload struct {
	ShareID identity.ID `json:"shareId"`
}

func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{jobCode: func(ctx context.Context, raw json.RawMessage) error {
		var p codePayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		minutes, err := settings.Int(ctx, s.pool, settings.ShareOTPMinutes)
		if err != nil {
			return err
		}
		code, err := secret.NewCode()
		if err != nil {
			return err
		}
		var email, competence string
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `
				SELECT l.recipient_email, p.competence FROM share_links l
				JOIN accounting_packages k ON k.id = l.package_id JOIN fiscal_periods p ON p.id = k.period_id
				WHERE l.id = $1 AND l.revoked_at IS NULL AND l.expires_at > now() FOR UPDATE OF l`, p.ShareID).Scan(&email, &competence); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE share_otps SET consumed_at = now() WHERE share_id = $1 AND consumed_at IS NULL`, p.ShareID); err != nil {
				return err
			}
			id := identity.New()
			_, err := tx.Exec(ctx, `INSERT INTO share_otps (id, share_id, code_hash, expires_at) VALUES ($1, $2, $3, now() + $4::interval)`,
				id, p.ShareID, secret.HashCode(s.key, id.String(), code), time.Duration(minutes)*time.Minute)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // revogado ou vencido antes do envio
		}
		if err != nil {
			return err
		}
		// Nada escrito por usuários entra na mensagem, para que ela não sirva a golpes.
		return s.mail.Send(ctx, email, "Seu código de acesso do NotaX", fmt.Sprintf(
			"Seu código para abrir o pacote contábil de %s é:\n\n%s\n\nEle vale por %d minutos. Não o informe a ninguém. Se você não pediu este código, ignore a mensagem.\n",
			competence[5:]+"/"+competence[:4], code, minutes))
	}}
}

var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

// Verify confere o código e troca o token da sessão, agora autenticada.
func (s *Service) Verify(ctx context.Context, a Access, code string) (token string, expires time.Time, err error) {
	code = strings.Join(strings.Fields(code), "")
	if !codePattern.MatchString(code) {
		return "", expires, apperr.Validation(map[string]string{"code": "Informe os 6 dígitos do código."})
	}
	if err := s.limiter.Allow(ctx, ruleVerifyIP, httpx.Info(ctx).IP); err != nil {
		return "", expires, err
	}
	var values [3]int
	for i, key := range []string{settings.ShareOTPAttempts, settings.ShareMaxFailedCodes, settings.ShareSessionIdleMinutes} {
		if values[i], err = settings.Int(ctx, s.pool, key); err != nil {
			return "", expires, err
		}
	}
	maxAge, err := settings.Duration(ctx, s.pool, settings.ShareSessionMaxMinutes, time.Minute)
	if err != nil {
		return "", expires, err
	}
	token, hash, err := secret.New()
	if err != nil {
		return "", expires, err
	}
	// refused é devolvido só depois do COMMIT: a tentativa errada precisa ficar registrada.
	var refused error
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var full bool
		err := tx.QueryRow(ctx, `
			SELECT access_count >= max_accesses FROM share_links
			WHERE id = $1 AND revoked_at IS NULL AND expires_at > now() AND failed_attempts < $2 FOR UPDATE`, a.ShareID, values[1]).Scan(&full)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidLink()
		}
		if err != nil {
			return err
		}
		if full {
			return errLimit()
		}
		var otp identity.ID
		var want []byte
		err = tx.QueryRow(ctx, `
			UPDATE share_otps SET attempts = attempts + 1
			WHERE share_id = $1 AND consumed_at IS NULL AND expires_at > now() AND attempts < $2 RETURNING id, code_hash`, a.ShareID, values[0]).Scan(&otp, &want)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(apperr.KindUnprocessable, "CODE_EXPIRED", "O código venceu ou teve tentativas demais. Peça outro.")
		}
		if err != nil {
			return err
		}
		if !secret.Equal(want, secret.HashCode(s.key, otp.String(), code)) {
			refused = apperr.New(apperr.KindUnprocessable, "INVALID_CODE", "Código incorreto. Confira o último e-mail recebido.")
			if _, err := tx.Exec(ctx, `UPDATE share_links SET failed_attempts = failed_attempts + 1 WHERE id = $1`, a.ShareID); err != nil {
				return err
			}
			return record(ctx, tx, a.WorkspaceID, a.ShareID, "code_failed", nil)
		}
		if _, err := tx.Exec(ctx, `UPDATE share_otps SET consumed_at = now() WHERE id = $1`, otp); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE share_links SET access_count = access_count + 1, failed_attempts = 0, last_access_at = now() WHERE id = $1`, a.ShareID); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			UPDATE share_sessions SET token_hash = $2, authenticated_at = now(), last_seen_at = now(),
			       idle_expires_at = now() + LEAST($3::interval, $4::interval), absolute_expires_at = now() + $4::interval
			WHERE id = $1 AND authenticated_at IS NULL AND revoked_at IS NULL RETURNING absolute_expires_at`,
			a.SessionID, hash, time.Duration(values[2])*time.Minute, maxAge).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(apperr.KindConflict, "SHARE_ALREADY_AUTHENTICATED", "O acesso já foi liberado. Recarregue a página.")
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, a.WorkspaceID, a.ShareID, "access_granted", nil)
	})
	if err == nil {
		err = refused
	}
	if err != nil {
		return "", expires, err
	}
	return token, expires, nil
}

func (s *Service) Logout(ctx context.Context, a Access) error {
	if _, err := s.pool.Exec(ctx, `UPDATE share_sessions SET revoked_at = now() WHERE id = $1`, a.SessionID); err != nil {
		return err
	}
	return record(ctx, s.pool, a.WorkspaceID, a.ShareID, "logged_out", nil)
}

// SharedPackage é o que o contador vê ao entrar.
type SharedPackage struct {
	Competence    string          `json:"competence"`
	Version       int             `json:"version"`
	WorkspaceName string          `json:"workspaceName"`
	Size          int64           `json:"size"`
	SHA256        string          `json:"sha256"`
	CreatedAt     time.Time       `json:"createdAt"`
	FileName      string          `json:"fileName"`
	Summary       json.RawMessage `json:"summary"`
	ExpiresAt     time.Time       `json:"expiresAt"`
}

func (s *Service) Package(ctx context.Context, a Access) (SharedPackage, error) {
	p, err := s.packages.FindPackage(ctx, a.WorkspaceID, a.PackageID)
	if err != nil {
		return SharedPackage{}, err
	}
	out := SharedPackage{Competence: p.Competence, Version: p.Version, Size: p.Size, SHA256: p.SHA256, CreatedAt: p.CreatedAt, FileName: p.FileName, Summary: p.Summary, ExpiresAt: a.ExpiresAt}
	err = s.pool.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = $1`, a.WorkspaceID).Scan(&out.WorkspaceName)
	return out, err
}

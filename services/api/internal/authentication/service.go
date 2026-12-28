// Package authentication cuida de contas, sessões e recuperação de acesso.
package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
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

const (
	jobPasswordReset     = "auth.password_reset_email"
	jobEmailVerification = "auth.email_verification_email"

	purposeReset  = "password_reset"
	purposeVerify = "email_verification"

	ClientWeb    = "web"
	ClientMobile = "mobile"

	// SystemRoleDevelop identifica a conta que concluiu a instalação.
	SystemRoleDevelop = "develop"
	// SystemRoleSuperAdmin alcança o mesmo que a develop, que é quem o concede.
	SystemRoleSuperAdmin = "super_admin"
)

var (
	ruleRegisterIP   = ratelimit.Rule{Name: "register-ip", Limit: 10, Window: time.Hour, Setting: settings.LimitRegistrations}
	ruleLoginIP      = ratelimit.Rule{Name: "login-ip", Limit: 50, Window: 15 * time.Minute}
	ruleLoginAccount = ratelimit.Rule{Name: "login-account", Limit: 50, Window: 15 * time.Minute, Setting: settings.LimitLoginAccount}
	ruleLoginPair    = ratelimit.Rule{Name: "login-pair", Limit: 10, Window: 15 * time.Minute, Setting: settings.LimitLoginFailures}
	ruleEmailIP      = ratelimit.Rule{Name: "email-ip", Limit: 20, Window: time.Hour}
	ruleEmailTarget  = ratelimit.Rule{Name: "email-target", Limit: 3, Window: 15 * time.Minute}
	ruleTokenIP      = ratelimit.Rule{Name: "token-ip", Limit: 30, Window: 15 * time.Minute}
)

type User struct {
	ID            identity.ID `json:"id"`
	Name          string      `json:"name"`
	Email         string      `json:"email"`
	EmailVerified bool        `json:"emailVerified"`
	CreatedAt     time.Time   `json:"createdAt"`
	SystemRole    *string     `json:"systemRole"`
	// AvatarID muda a cada troca de foto. Nulo quando não há foto.
	AvatarID *identity.ID `json:"avatarId"`
}

// userColumns e fields precisam manter a mesma ordem.
const userColumns = `u.id, u.name, u.email, u.email_verified_at IS NOT NULL, u.created_at, u.system_role,
	(SELECT a.id FROM user_avatars a WHERE a.user_id = u.id)`

func (u *User) fields() []any {
	return []any{&u.ID, &u.Name, &u.Email, &u.EmailVerified, &u.CreatedAt, &u.SystemRole, &u.AvatarID}
}

type Session struct {
	ID         identity.ID `json:"id"`
	ClientType string      `json:"clientType"`
	UserAgent  string      `json:"userAgent"`
	IP         string      `json:"ip"`
	CreatedAt  time.Time   `json:"createdAt"`
	LastSeenAt time.Time   `json:"lastSeenAt"`
	ExpiresAt  time.Time   `json:"expiresAt"`
	Current    bool        `json:"current"`
}

// Principal é a identidade autenticada de uma requisição.
type Principal struct {
	User      User
	SessionID identity.ID
}

// Issued contém o token em claro, entregue uma única vez ao cliente.
type Issued struct {
	User      User
	Token     string
	ExpiresAt time.Time // validade máxima
}

// WorkspaceCreator cria o workspace inicial na transação do cadastro.
type WorkspaceCreator func(ctx context.Context, tx pgx.Tx, userID identity.ID, name, ip string) error

type Service struct {
	pool            *pgxpool.Pool
	limiter         *ratelimit.Limiter
	mail            *email.Service
	appURL          string
	appSecret       string
	createWorkspace WorkspaceCreator
	dummyHash       string
}

func NewService(ctx context.Context, pool *pgxpool.Pool, limiter *ratelimit.Limiter, mail *email.Service, appURL, appSecret string, create WorkspaceCreator) (*Service, error) {
	dummy, err := hashPassword(ctx, "senha usada apenas para igualar o tempo de resposta")
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, limiter: limiter, mail: mail, appURL: appURL, appSecret: appSecret, createWorkspace: create, dummyHash: dummy}, nil
}

type RegisterInput struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	ClientType string `json:"clientType"`
}

// SetupRequired informa se a instalação ainda não tem nenhuma conta.
func (s *Service) SetupRequired(ctx context.Context) (required bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM users)`).Scan(&required)
	return required, err
}

// Access é o que a tela de entrada pode oferecer a quem não entrou.
type Access struct {
	Required             bool `json:"required"`
	RegistrationEnabled  bool `json:"registrationEnabled"`
	PasswordResetEnabled bool `json:"passwordResetEnabled"`
	ShowServer           bool `json:"showServer"`
}

func (s *Service) Access(ctx context.Context) (a Access, err error) {
	if a.Required, err = s.SetupRequired(ctx); err != nil {
		return a, err
	}
	if a.RegistrationEnabled, err = settings.Bool(ctx, s.pool, settings.RegistrationEnabled); err != nil {
		return a, err
	}
	if a.PasswordResetEnabled, err = settings.Bool(ctx, s.pool, settings.PasswordResetEnabled); err != nil {
		return a, err
	}
	a.ShowServer, err = settings.Bool(ctx, s.pool, settings.ShowServer)
	return a, err
}

type SetupInput struct {
	RegisterInput
	SetupCode string `json:"setupCode"`
}

func setupDone() error {
	return apperr.New(apperr.KindConflict, "SETUP_DONE", "A instalação já foi concluída. Entre com a sua conta.")
}

// Setup cria a primeira conta, com o papel develop, para quem tem o código mostrado
// no servidor. O e-mail é aceito como confirmado, para que a instalação não dependa
// do SMTP.
func (s *Service) Setup(ctx context.Context, in SetupInput) (Issued, error) {
	if required, err := s.SetupRequired(ctx); err != nil {
		return Issued{}, err
	} else if !required {
		return Issued{}, setupDone()
	}
	if ok, err := secret.IsSetupCode(s.appSecret, in.SetupCode); err != nil {
		return Issued{}, err
	} else if !ok {
		return Issued{}, apperr.Validation(map[string]string{"setupCode": "Código incorreto. Veja o código no servidor, com o comando abaixo."})
	}
	return s.createAccount(ctx, in.RegisterInput, true)
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (Issued, error) {
	return s.createAccount(ctx, in, false)
}

func (s *Service) createAccount(ctx context.Context, in RegisterInput, setup bool) (Issued, error) {
	info := httpx.Info(ctx)
	v := validation.Errors{}
	in.Name = v.Name("name", in.Name)
	in.Email = v.Email("email", in.Email)
	v.Password("password", in.Password)
	in.ClientType = clientType(v, in.ClientType)
	if err := v.Err(); err != nil {
		return Issued{}, err
	}
	if err := s.limiter.Allow(ctx, ruleRegisterIP, info.Network()); err != nil {
		return Issued{}, err
	}
	required, err := s.SetupRequired(ctx)
	if err != nil {
		return Issued{}, err
	}
	if setup && !required {
		return Issued{}, setupDone()
	}
	if !setup && required {
		return Issued{}, apperr.New(apperr.KindConflict, "SETUP_REQUIRED", "Conclua a instalação antes de criar outras contas.")
	}
	enabled, err := settings.Bool(ctx, s.pool, settings.RegistrationEnabled)
	if err != nil {
		return Issued{}, err
	}
	if !enabled && !setup {
		return Issued{}, apperr.New(apperr.KindForbidden, "REGISTRATION_DISABLED", "O cadastro está desativado nesta instalação.")
	}
	hash, err := hashPassword(ctx, in.Password)
	if err != nil {
		return Issued{}, err
	}

	var out Issued
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		u := User{ID: identity.New(), Name: in.Name, Email: in.Email}
		event := "user_registered"
		if setup {
			role := SystemRoleDevelop
			u.SystemRole, u.EmailVerified, event = &role, true, "setup_completed"
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO users (id, name, email, password_hash, system_role, email_verified_at)
			VALUES ($1, $2, $3, $4, $5, CASE WHEN $6 THEN now() END) RETURNING created_at`,
			u.ID, u.Name, u.Email, hash, u.SystemRole, u.EmailVerified).Scan(&u.CreatedAt)
		if database.IsUniqueViolation(err, "users_system_role_key") {
			return setupDone()
		}
		if database.IsUniqueViolation(err, "users_email_key") {
			return emailTaken()
		}
		if err != nil {
			return err
		}
		if err := s.createWorkspace(ctx, tx, u.ID, initialWorkspaceName(u.Name), info.IP); err != nil {
			return err
		}
		if !u.EmailVerified {
			if err := jobs.Enqueue(ctx, tx, jobEmailVerification, userPayload{u.ID}); err != nil {
				return err
			}
		}
		if err := audit.SecurityEvent(ctx, tx, u.ID, event, info.IP); err != nil {
			return err
		}
		out, err = s.issue(ctx, tx, u, in.ClientType)
		return err
	})
	return out, err
}

// initialWorkspaceName inclui o nome da pessoa para distinguir workspaces compartilhados.
func initialWorkspaceName(name string) string {
	first := []rune(strings.Fields(name)[0])
	return "Notas de " + string(first[:min(len(first), 60)])
}

type LoginInput struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	ClientType string `json:"clientType"`
}

func (s *Service) Login(ctx context.Context, in LoginInput) (Issued, error) {
	info := httpx.Info(ctx)
	v := validation.Errors{}
	in.Email = v.Email("email", in.Email)
	if in.Password == "" || len(in.Password) > 256 {
		v["password"] = "Informe a senha."
	}
	in.ClientType = clientType(v, in.ClientType)
	if err := v.Err(); err != nil {
		return Issued{}, err
	}
	for _, c := range []struct {
		rule    ratelimit.Rule
		subject string
	}{{ruleLoginIP, info.Network()}, {ruleLoginPair, info.Network() + "|" + in.Email}} {
		if err := s.limiter.Allow(ctx, c.rule, c.subject); err != nil {
			return Issued{}, err
		}
	}
	// Este limite soma as tentativas de todos os lugares. Quem já entrou de onde está não
	// é barrado por ele: errar a senha de alguém não pode deixar a pessoa de fora.
	if limited := s.limiter.Allow(ctx, ruleLoginAccount, in.Email); limited != nil {
		if known, err := s.knownNetwork(ctx, in.Email, info.Network()); err != nil {
			return Issued{}, err
		} else if !known {
			var e *apperr.Error
			if errors.As(limited, &e) { // igual para e-mails sem conta
				e.Message = "Muitas tentativas de entrar com este e-mail. Aguarde ou redefina a senha para entrar agora."
			}
			return Issued{}, limited
		}
	}

	var u User
	var hash string
	err := s.pool.QueryRow(ctx, `SELECT `+userColumns+`, u.password_hash FROM users u WHERE u.email = $1`, in.Email).
		Scan(append(u.fields(), &hash)...)
	if errors.Is(err, pgx.ErrNoRows) {
		hash = s.dummyHash
	} else if err != nil {
		return Issued{}, err
	}
	ok, err := verifyPassword(ctx, in.Password, hash)
	if err != nil {
		return Issued{}, err
	}
	if !ok || u.ID == "" {
		if err := audit.SecurityEvent(ctx, s.pool, u.ID, "login_failed", info.IP); err != nil {
			return Issued{}, err
		}
		return Issued{}, apperr.New(apperr.KindUnauthenticated, "INVALID_CREDENTIALS", "E-mail ou senha incorretos.")
	}

	var out Issued
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// O bloqueio impede criar sessão com uma senha trocada durante o login.
		var current string
		var suspended bool
		if err := tx.QueryRow(ctx, `SELECT password_hash, suspended_at IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, u.ID).Scan(&current, &suspended); err != nil {
			return err
		}
		if current != hash {
			return apperr.New(apperr.KindUnauthenticated, "INVALID_CREDENTIALS", "E-mail ou senha incorretos.")
		}
		if suspended {
			return apperr.New(apperr.KindForbidden, "ACCOUNT_SUSPENDED", "Esta conta está suspensa. Fale com quem administra a instalação.")
		}
		if err := audit.SecurityEvent(ctx, tx, u.ID, "login_succeeded", info.IP); err != nil {
			return err
		}
		out, err = s.issue(ctx, tx, u, in.ClientType)
		return err
	})
	return out, err
}

// knownNetwork informa se a pessoa já provou, a partir desta rede, que a conta é dela.
// Redefinir a senha também conta. O que veio antes de a conta ser reivindicada pela dona
// do e-mail pode ser de outra pessoa e é ignorado.
func (s *Service) knownNetwork(ctx context.Context, email, network string) (bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT e.ip FROM security_events e JOIN users u ON u.id = e.user_id
		WHERE u.email = $1 AND e.kind IN ('login_succeeded', 'password_reset', 'setup_completed', 'user_registered', 'account_claimed')
		  AND e.id >= COALESCE((SELECT max(c.id) FROM security_events c WHERE c.user_id = u.id AND c.kind = 'account_claimed'), '')`, email)
	if err != nil {
		return false, err
	}
	ips, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return slices.ContainsFunc(ips, func(ip string) bool { return ip != "" && httpx.Network(ip) == network }), err
}

func (s *Service) issue(ctx context.Context, tx pgx.Tx, u User, client string) (Issued, error) {
	idle, err := settings.Duration(ctx, tx, settings.SessionIdleMinutes, time.Minute)
	if err != nil {
		return Issued{}, err
	}
	maxAge, err := settings.Duration(ctx, tx, settings.SessionMaxMinutes, time.Minute)
	if err != nil {
		return Issued{}, err
	}
	token, hash, err := secret.New()
	if err != nil {
		return Issued{}, err
	}
	info := httpx.Info(ctx)
	out := Issued{User: u, Token: token}
	err = tx.QueryRow(ctx, `
		INSERT INTO user_sessions (id, user_id, token_hash, client_type, user_agent, ip, idle_expires_at, absolute_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + LEAST($7::interval, $8::interval), now() + $8::interval)
		RETURNING absolute_expires_at`,
		identity.New(), u.ID, hash, client, info.UserAgent, info.IP, idle, maxAge).Scan(&out.ExpiresAt)
	return out, err
}

// Authenticate valida o token sempre no PostgreSQL, para que a revogação seja imediata.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	var p Principal
	var stale bool
	err := s.pool.QueryRow(ctx, `
		SELECT s.id, s.last_seen_at < now() - interval '1 minute', `+userColumns+`
		FROM user_sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND u.suspended_at IS NULL
		  AND s.idle_expires_at > now() AND s.absolute_expires_at > now()`, secret.Hash(token)).
		Scan(append([]any{&p.SessionID, &stale}, p.User.fields()...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperr.Unauthenticated()
	}
	if err != nil {
		return p, err
	}
	if stale {
		idle, err := settings.Duration(ctx, s.pool, settings.SessionIdleMinutes, time.Minute)
		if err != nil {
			return p, err
		}
		if _, err := s.pool.Exec(ctx, `
			UPDATE user_sessions SET last_seen_at = now(), idle_expires_at = LEAST(now() + $2::interval, absolute_expires_at)
			WHERE id = $1 AND revoked_at IS NULL`, p.SessionID, idle); err != nil {
			return p, err
		}
	}
	return p, nil
}

// Refresh troca o token da sessão. A validade máxima não é estendida.
func (s *Service) Refresh(ctx context.Context, p Principal, oldToken string) (Issued, error) {
	idle, err := settings.Duration(ctx, s.pool, settings.SessionIdleMinutes, time.Minute)
	if err != nil {
		return Issued{}, err
	}
	token, hash, err := secret.New()
	if err != nil {
		return Issued{}, err
	}
	out := Issued{User: p.User, Token: token}
	err = s.pool.QueryRow(ctx, `
		UPDATE user_sessions SET token_hash = $1, last_seen_at = now(),
		       idle_expires_at = LEAST(now() + $2::interval, absolute_expires_at)
		WHERE id = $3 AND token_hash = $4 AND revoked_at IS NULL
		  AND idle_expires_at > now() AND absolute_expires_at > now()
		RETURNING absolute_expires_at`, hash, idle, p.SessionID, secret.Hash(oldToken)).Scan(&out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Issued{}, apperr.Unauthenticated()
	}
	return out, err
}

func (s *Service) Logout(ctx context.Context, p Principal) error {
	return s.RevokeSession(ctx, p, p.SessionID)
}

func (s *Service) Sessions(ctx context.Context, p Principal, page httpx.Page) (httpx.List[Session], error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, client_type, user_agent, ip, created_at, last_seen_at, idle_expires_at, id = $2 AS current
		FROM user_sessions
		WHERE user_id = $1 AND revoked_at IS NULL AND idle_expires_at > now() AND absolute_expires_at > now()
		  AND ($3::text = '' OR id < $3::text)
		ORDER BY id DESC LIMIT $4`, p.User.ID, p.SessionID, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Session]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Session])
	return httpx.NewList(items, page, func(s Session) identity.ID { return s.ID }), err
}

func (s *Service) RevokeSession(ctx context.Context, p Principal, id identity.ID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, p.User.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound()
		}
		return audit.SecurityEvent(ctx, tx, p.User.ID, "session_revoked", httpx.Info(ctx).IP)
	})
}

type emailPayload struct {
	Email string `json:"email"`
}

type userPayload struct {
	UserID identity.ID `json:"userId"`
}

// RequestPasswordReset responde igual para e-mails existentes ou não; a
// existência da conta só é verificada depois, pelo worker.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	v := validation.Errors{}
	email = v.Email("email", email)
	if err := v.Err(); err != nil {
		return err
	}
	if err := s.limiter.Allow(ctx, ruleEmailIP, httpx.Info(ctx).Network()); err != nil {
		return err
	}
	if err := s.limiter.Allow(ctx, ruleEmailTarget, "reset|"+email); err != nil {
		return err
	}
	enabled, err := settings.Bool(ctx, s.pool, settings.PasswordResetEnabled)
	if err != nil {
		return err
	}
	if !enabled {
		return apperr.New(apperr.KindForbidden, "PASSWORD_RESET_DISABLED", "A recuperação de senha está desativada nesta instalação. Peça um link de acesso a quem administra o NotaX.")
	}
	return jobs.Enqueue(ctx, s.pool, jobPasswordReset, emailPayload{email})
}

func (s *Service) ConfirmPasswordReset(ctx context.Context, token, password string) error {
	info := httpx.Info(ctx)
	if err := s.limiter.Allow(ctx, ruleTokenIP, info.Network()); err != nil {
		return err
	}
	v := validation.Errors{}
	v.Password("password", password)
	if err := v.Err(); err != nil {
		return err
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := consumeToken(ctx, tx, token, purposeReset)
		if err != nil {
			return err
		}
		var to string
		var verified bool
		if err := tx.QueryRow(ctx, `SELECT email, email_verified_at IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&to, &verified); err != nil {
			return err
		}
		// Quem recebeu o link comprovou o controle do e-mail.
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, email_verified_at = COALESCE(email_verified_at, now()), updated_at = now() WHERE id = $1`, userID, hash); err != nil {
			return err
		}
		if verified { // no primeiro acesso não há o que avisar
			if err := jobs.Enqueue(ctx, tx, jobSecurityNotice, noticePayload{to, noticePassword}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return err
		}
		if err := revokeTokens(ctx, tx, userID); err != nil {
			return err
		}
		return audit.SecurityEvent(ctx, tx, userID, "password_reset", info.IP)
	})
}

func (s *Service) RequestEmailVerification(ctx context.Context, p Principal) error {
	if p.User.EmailVerified {
		return nil
	}
	if err := s.limiter.Allow(ctx, ruleEmailTarget, "verify|"+p.User.Email); err != nil {
		return err
	}
	return jobs.Enqueue(ctx, s.pool, jobEmailVerification, userPayload{p.User.ID})
}

// ConfirmEmail exige também a sessão ou a senha da conta. Só o clique não basta: alguém
// poderia cadastrar o e-mail de outra pessoa e esperar que ela confirmasse.
func (s *Service) ConfirmEmail(ctx context.Context, p Principal, token, password string) error {
	info := httpx.Info(ctx)
	if err := s.limiter.Allow(ctx, ruleTokenIP, info.Network()); err != nil {
		return err
	}
	var owner identity.ID
	err := s.pool.QueryRow(ctx, `SELECT user_id FROM user_tokens WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()`,
		secret.Hash(token), purposeVerify).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalidToken()
	}
	if err != nil {
		return err
	}
	if p.User.ID != owner {
		if password == "" {
			return apperr.New(apperr.KindUnprocessable, "PASSWORD_REQUIRED", "Digite a senha da conta para confirmar o e-mail.")
		}
		if _, err := s.checkPassword(ctx, owner, "password", password); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := consumeToken(ctx, tx, token, purposeVerify)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now() WHERE id = $1`, userID); err != nil {
			return err
		}
		return audit.SecurityEvent(ctx, tx, userID, "email_verified", info.IP)
	})
}

func consumeToken(ctx context.Context, tx pgx.Tx, token, purpose string) (identity.ID, error) {
	var userID identity.ID
	err := tx.QueryRow(ctx, `
		UPDATE user_tokens SET used_at = now()
		WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id`, secret.Hash(token), purpose).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", invalidToken()
	}
	return userID, err
}

func invalidToken() error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_TOKEN", "Este link é inválido ou expirou. Solicite um novo.")
}

func (s *Service) createToken(ctx context.Context, userID identity.ID, purpose, ttlKey string) (string, error) {
	ttl, err := settings.Duration(ctx, s.pool, ttlKey, time.Minute)
	if err != nil {
		return "", err
	}
	return s.createTokenFor(ctx, userID, purpose, ttl, "", nil)
}

// createTokenFor invalida os links anteriores, menos os de senha: qualquer pessoa pode
// pedi-los e inutilizaria o que a dona da conta acabou de receber. O uso de um deles
// invalida os demais. newEmail só existe na troca de e-mail. O check opcional roda com a conta bloqueada.
func (s *Service) createTokenFor(ctx context.Context, userID identity.ID, purpose string, ttl time.Duration, newEmail string, check func(pgx.Tx) error) (string, error) {
	token, hash, err := secret.New()
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
			return err
		}
		if check != nil {
			if err := check(tx); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE user_tokens SET used_at = now() WHERE user_id = $1 AND purpose = $2 AND purpose <> $3 AND used_at IS NULL`, userID, purpose, purposeReset); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO user_tokens (id, user_id, purpose, token_hash, expires_at, new_email) VALUES ($1, $2, $3, $4, now() + $5::interval, NULLIF($6, ''))`,
			identity.New(), userID, purpose, hash, ttl, newEmail)
		return err
	})
	return token, err
}

// JobHandlers gera o token somente no envio, para que ele nunca fique gravado na fila.
func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{
		jobEmailChange:    s.sendEmailChange,
		jobSecurityNotice: s.sendSecurityNotice,
		jobAccountAccess:  s.sendAccountAccess,
		jobPasswordReset: func(ctx context.Context, raw json.RawMessage) error {
			var p emailPayload
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			var id identity.ID
			err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, p.Email).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			token, err := s.createToken(ctx, id, purposeReset, settings.PasswordResetMinutes)
			if err != nil {
				return err
			}
			return s.mail.Send(ctx, p.Email, email.PasswordReset, email.Vars{"link": s.appURL + "/redefinir-senha#token=" + token})
		},
		jobEmailVerification: func(ctx context.Context, raw json.RawMessage) error {
			var p userPayload
			if err := json.Unmarshal(raw, &p); err != nil {
				return err
			}
			var to string
			err := s.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1 AND email_verified_at IS NULL`, p.UserID).Scan(&to)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			token, err := s.createToken(ctx, p.UserID, purposeVerify, settings.EmailVerificationMinutes)
			if err != nil {
				return err
			}
			return s.mail.Send(ctx, to, email.EmailVerification, email.Vars{"link": s.appURL + "/confirmar-email#token=" + token})
		},
	}
}

func clientType(v validation.Errors, c string) string {
	switch c {
	case "":
		return ClientWeb
	case ClientWeb, ClientMobile:
	default:
		v["clientType"] = "Use web ou mobile."
	}
	return c
}

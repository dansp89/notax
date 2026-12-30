// Package sharing entrega um pacote contábil ao contador por um portal
// temporário. O acesso exige o link e um código enviado ao e-mail informado.
package sharing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/accounting"
	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/bulk"
	"notax/api/internal/core/identity"
	"notax/api/internal/core/secret"
	"notax/api/internal/core/validation"
	"notax/api/internal/email"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/settings"
)

const (
	jobCode = "share.code_email"

	// maxAccesses limita o que pode ser pedido em um único link.
	maxAccesses = 100
	// pendingTTL é o prazo para digitar o código depois de abrir o link.
	pendingTTL = 15 * time.Minute
	// sealPurpose separa a chave dos links das demais derivadas do APP_SECRET.
	sealPurpose = "notax/share-link"
)

var (
	ruleCreate   = ratelimit.Rule{Name: "share-create", Limit: 30, Window: time.Hour}
	ruleOpenIP   = ratelimit.Rule{Name: "share-open-ip", Limit: 30, Window: 15 * time.Minute}
	ruleCode     = ratelimit.Rule{Name: "share-code", Limit: 10, Window: time.Hour}
	ruleVerifyIP = ratelimit.Rule{Name: "share-verify-ip", Limit: 30, Window: 15 * time.Minute}
	ruleDownload = ratelimit.Rule{Name: "share-download", Limit: 300, Window: time.Hour}
)

type Service struct {
	pool     *pgxpool.Pool
	limiter  *ratelimit.Limiter
	mail     *email.Service
	packages *accounting.Service
	appURL   string
	key      []byte
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, mail *email.Service, packages *accounting.Service, appURL, key string) *Service {
	return &Service{pool: pool, limiter: limiter, mail: mail, packages: packages, appURL: appURL, key: []byte(key)}
}

type Actor struct {
	UserID, WorkspaceID identity.ID
	EmailVerified       bool
}

func (s *Service) require(ctx context.Context, a Actor) error {
	_, err := authorization.Require(ctx, s.pool, a.UserID, a.WorkspaceID, authorization.AccountingShare)
	return err
}

// Share é um link de compartilhamento visto por quem o criou.
type Share struct {
	ID             identity.ID `json:"id"`
	PackageID      identity.ID `json:"packageId"`
	Competence     string      `json:"competence"`
	PackageVersion int         `json:"packageVersion"`
	RecipientEmail string      `json:"recipientEmail"`
	Status         string      `json:"status"`
	ExpiresAt      time.Time   `json:"expiresAt"`
	MaxAccesses    int         `json:"maxAccesses"`
	AccessCount    int         `json:"accessCount"`
	LastAccessAt   *time.Time  `json:"lastAccessAt"`
	CreatedByName  *string     `json:"createdByName"`
	CreatedAt      time.Time   `json:"createdAt"`
	RevokedAt      *time.Time  `json:"revokedAt"`
	// HasLink é falso nos links antigos, dos quais só existe o hash.
	HasLink bool `json:"hasLink"`
}

const shareStatus = `
	CASE WHEN l.revoked_at IS NOT NULL THEN 'revoked'
	     WHEN l.expires_at <= now() THEN 'expired'
	     WHEN l.failed_attempts >= (SELECT value::text::int FROM system_settings WHERE key = 'share.max_failed_codes') THEN 'blocked'
	     WHEN l.access_count >= l.max_accesses THEN 'exhausted'
	     ELSE 'active' END`

const shareSelect = `
	SELECT l.id, l.package_id, p.competence, k.version, l.recipient_email,` + shareStatus + `,
	       l.expires_at, l.max_accesses, l.access_count, l.last_access_at, u.name, l.created_at, l.revoked_at, l.token_sealed IS NOT NULL
	FROM share_links l
	JOIN accounting_packages k ON k.id = l.package_id
	JOIN fiscal_periods p ON p.id = k.period_id
	LEFT JOIN users u ON u.id = l.created_by
	WHERE l.workspace_id = $1 `

func getShare(ctx context.Context, q database.Querier, ws, id identity.ID) (Share, error) {
	rows, err := q.Query(ctx, shareSelect+`AND l.id = $2`, ws, id)
	if err != nil {
		return Share{}, err
	}
	out, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Share])
	if errors.Is(err, pgx.ErrNoRows) {
		return out, apperr.NotFound()
	}
	return out, err
}

type CreateInput struct {
	RecipientEmail string `json:"recipientEmail"`
	ExpiresInDays  *int   `json:"expiresInDays"`
	MaxAccesses    *int   `json:"maxAccesses"`
}

// Created contém o link em claro.
type Created struct {
	Share Share  `json:"share"`
	URL   string `json:"url"`
}

func (s *Service) Create(ctx context.Context, a Actor, packageID identity.ID, in CreateInput) (Created, error) {
	var out Created
	if err := s.require(ctx, a); err != nil {
		return out, err
	}
	// O portal envia e-mail ao endereço informado: exige uma conta identificável.
	if !a.EmailVerified {
		return out, apperr.New(apperr.KindForbidden, "EMAIL_NOT_VERIFIED", "Confirme seu e-mail antes de compartilhar.")
	}
	days, err := settings.Int(ctx, s.pool, settings.ShareLinkDays)
	if err != nil {
		return out, err
	}
	maxDays, err := settings.Int(ctx, s.pool, settings.ShareLinkMaxDays)
	if err != nil {
		return out, err
	}
	accesses, err := settings.Int(ctx, s.pool, settings.ShareMaxAccesses)
	if err != nil {
		return out, err
	}
	v := validation.Errors{}
	in.RecipientEmail = v.Email("recipientEmail", in.RecipientEmail)
	if in.ExpiresInDays != nil {
		if days = *in.ExpiresInDays; days < 1 || days > maxDays {
			v["expiresInDays"] = fmt.Sprintf("Use de 1 a %d dias.", maxDays)
		}
	}
	if in.MaxAccesses != nil {
		if accesses = *in.MaxAccesses; accesses < 1 || accesses > maxAccesses {
			v["maxAccesses"] = fmt.Sprintf("Use de 1 a %d acessos.", maxAccesses)
		}
	}
	if err := v.Err(); err != nil {
		return out, err
	}
	p, err := s.packages.FindPackage(ctx, a.WorkspaceID, packageID)
	if err != nil {
		return out, err
	}
	if err := s.limiter.Allow(ctx, ruleCreate, a.UserID.String()); err != nil {
		return out, err
	}
	token, hash, err := secret.New()
	if err != nil {
		return out, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var old bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounting_package_documents WHERE package_id = $1 AND snapshot IS NULL)`, packageID).Scan(&old); err != nil {
			return err
		}
		if old {
			return apperr.New(apperr.KindUnprocessable, "PACKAGE_NOT_SHAREABLE", "Este pacote é de uma versão anterior do NotaX. Reabra e feche o mês para compartilhar.")
		}
		id := identity.New()
		sealed, err := secret.Seal(string(s.key), sealPurpose, id.String(), []byte(token))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO share_links (id, workspace_id, package_id, recipient_email, token_hash, token_sealed, expires_at, max_accesses, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval, $8, $9)`,
			id, a.WorkspaceID, packageID, in.RecipientEmail, hash, sealed, time.Duration(days)*24*time.Hour, accesses, a.UserID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, a, "share.created", id, p.Competence, p.Version); err != nil {
			return err
		}
		out.Share, err = getShare(ctx, tx, a.WorkspaceID, id)
		return err
	})
	out.URL = s.url(token)
	return out, err
}

// url põe o segredo no fragmento: ele não chega a servidores nem a registros de acesso.
func (s *Service) url(token string) string { return s.appURL + "/contador#token=" + token }

type Link struct {
	URL string `json:"url"`
}

// Link mostra de novo um link ativo a quem pode compartilhar, seja quem for que
// o criou. A consulta fica na auditoria.
func (s *Service) Link(ctx context.Context, a Actor, id identity.ID) (Link, error) {
	if err := s.require(ctx, a); err != nil {
		return Link{}, err
	}
	share, err := getShare(ctx, s.pool, a.WorkspaceID, id)
	if err != nil {
		return Link{}, err
	}
	if share.Status != "active" {
		return Link{}, apperr.New(apperr.KindUnprocessable, "SHARE_NOT_ACTIVE", "Este link não funciona mais. Crie outro.")
	}
	unavailable := apperr.New(apperr.KindUnprocessable, "SHARE_LINK_UNAVAILABLE", "Este link não pode ser mostrado de novo. Crie outro.")
	if !share.HasLink {
		return Link{}, unavailable
	}
	var token []byte
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var sealed []byte
		if err := tx.QueryRow(ctx, `SELECT token_sealed FROM share_links WHERE workspace_id = $1 AND id = $2`, a.WorkspaceID, id).Scan(&sealed); err != nil {
			return err
		}
		if token, err = secret.Open(string(s.key), sealPurpose, id.String(), sealed); err != nil {
			return unavailable // revogado neste instante ou APP_SECRET trocado
		}
		return s.audit(ctx, tx, a, "share.link_viewed", id, share.Competence, share.PackageVersion)
	})
	if err != nil {
		return Link{}, err
	}
	return Link{URL: s.url(string(token))}, nil
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, a Actor, action string, id identity.ID, competence string, version int) error {
	return audit.Record(ctx, tx, auditEntry(ctx, a, action, id, competence, version))
}

func auditEntry(ctx context.Context, a Actor, action string, id identity.ID, competence string, version int) audit.Entry {
	return audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: action, EntityType: "share_link", EntityID: id,
		IP: httpx.Info(ctx).IP, Metadata: map[string]any{"competence": competence, "packageVersion": version}}
}

// Filter escolhe os links. O status ended reúne todos os que não funcionam mais.
type Filter struct {
	PeriodID   string `json:"periodId"`
	Competence string `json:"competence"`
	Status     string `json:"status"`
	Search     string `json:"q"` // e-mail do contador
}

var competencePattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func (f *Filter) check() error {
	fields := map[string]string{}
	if _, err := identity.Parse(f.PeriodID); f.PeriodID != "" && err != nil {
		fields["periodId"] = "Identificador inválido."
	}
	if f.Competence != "" && !competencePattern.MatchString(f.Competence) {
		fields["competence"] = "Use o formato AAAA-MM."
	}
	if !slices.Contains([]string{"", "active", "ended", "revoked", "expired", "blocked", "exhausted"}, f.Status) {
		fields["status"] = "Situação desconhecida."
	}
	if f.Search = strings.TrimSpace(f.Search); len(f.Search) > 200 || !utf8.ValidString(f.Search) || strings.ContainsRune(f.Search, 0) {
		fields["q"] = "Use um texto de até 200 caracteres."
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// matching continua o WHERE de shareSelect, com os parâmetros de Filter.args.
const matching = `
	AND ($2::text = '' OR k.period_id = $2) AND ($3::text = '' OR p.competence = $3)
	AND ($4::text = '' OR ($4 = 'ended' AND ` + shareStatus + ` <> 'active') OR ` + shareStatus + ` = $4)
	AND ($5::text = '' OR strpos(l.recipient_email, lower($5::text)) > 0) `

func (f Filter) args(ws identity.ID, more ...any) []any {
	return append([]any{ws, f.PeriodID, f.Competence, f.Status, f.Search}, more...)
}

func (s *Service) List(ctx context.Context, a Actor, f Filter, page httpx.Page) (httpx.List[Share], error) {
	if err := s.require(ctx, a); err != nil {
		return httpx.List[Share]{}, err
	}
	if err := f.check(); err != nil {
		return httpx.List[Share]{}, err
	}
	rows, err := s.pool.Query(ctx, shareSelect+matching+`AND ($6::text = '' OR l.id < $6::text)
		ORDER BY l.id DESC LIMIT $7`, f.args(a.WorkspaceID, page.Cursor, page.Limit+1)...)
	if err != nil {
		return httpx.List[Share]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Share])
	return httpx.NewList(items, page, func(x Share) identity.ID { return x.ID }), err
}

// Revoke encerra o link e as sessões abertas por ele. Repetir não tem efeito.
func (s *Service) Revoke(ctx context.Context, a Actor, id identity.ID) (Share, error) {
	if err := s.require(ctx, a); err != nil {
		return Share{}, err
	}
	var out Share
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE share_links SET revoked_at = now(), revoked_by = $3, token_sealed = NULL WHERE workspace_id = $1 AND id = $2 AND revoked_at IS NULL`, a.WorkspaceID, id, a.UserID)
		if err != nil {
			return err
		}
		if out, err = getShare(ctx, tx, a.WorkspaceID, id); err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return s.audit(ctx, tx, a, "share.revoked", id, out.Competence, out.PackageVersion)
	})
	return out, err
}

type BulkInput struct {
	Action string `json:"action"` // revoke ou delete
	bulk.Selection[Filter]
}

// Bulk revoga ou apaga vários links. Apagar também encerra o acesso e leva junto o
// registro de acessos do link; a auditoria fica. Os que já não valem não são revogados.
func (s *Service) Bulk(ctx context.Context, a Actor, in BulkInput) (out bulk.Result, err error) {
	if err := s.require(ctx, a); err != nil {
		return out, err
	}
	action := map[string]string{"revoke": "share.revoked", "delete": "share.deleted"}[in.Action]
	if action == "" {
		return out, apperr.Validation(map[string]string{"action": "Use revoke ou delete."})
	}
	f, err := in.Check()
	if err != nil {
		return out, err
	}
	if in.Filter != nil {
		in.IDs = nil
	}
	if err := f.check(); err != nil {
		return out, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, shareSelect+matching+`AND ($6::text[] IS NULL OR l.id = ANY($6::text[])) ORDER BY l.id FOR UPDATE OF l`, f.args(a.WorkspaceID, in.IDs)...)
		if err != nil {
			return err
		}
		shares, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Share])
		if err != nil {
			return err
		}
		var ids []identity.ID
		var entries []audit.Entry
		for _, x := range shares {
			if in.Action == "revoke" && (x.Status == "revoked" || x.Status == "expired") {
				out.Skipped++
				continue
			}
			ids = append(ids, x.ID)
			entries = append(entries, auditEntry(ctx, a, action, x.ID, x.Competence, x.PackageVersion))
		}
		out.Count = len(ids)
		if in.DryRun {
			return nil
		}
		if err := in.Confirm(len(ids)); err != nil {
			return err
		}
		if in.Action == "revoke" {
			_, err = tx.Exec(ctx, `UPDATE share_links SET revoked_at = now(), revoked_by = $3, token_sealed = NULL WHERE workspace_id = $1 AND id = ANY($2::text[])`, a.WorkspaceID, ids, a.UserID)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM share_links WHERE workspace_id = $1 AND id = ANY($2::text[])`, a.WorkspaceID, ids)
		}
		if err != nil {
			return err
		}
		return audit.RecordMany(ctx, tx, entries)
	})
	return out, err
}

type AccessLog struct {
	ID        identity.ID     `json:"id"`
	Action    string          `json:"action"`
	Details   json.RawMessage `json:"details"`
	IP        string          `json:"ip"`
	UserAgent string          `json:"userAgent"`
	CreatedAt time.Time       `json:"createdAt"`
}

func (s *Service) Accesses(ctx context.Context, a Actor, id identity.ID, page httpx.Page) (httpx.List[AccessLog], error) {
	if err := s.require(ctx, a); err != nil {
		return httpx.List[AccessLog]{}, err
	}
	if _, err := getShare(ctx, s.pool, a.WorkspaceID, id); err != nil {
		return httpx.List[AccessLog]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, action, details, ip, user_agent, created_at FROM share_access_logs
		WHERE workspace_id = $1 AND share_id = $2 AND ($3::text = '' OR id < $3::text) ORDER BY id DESC LIMIT $4`, a.WorkspaceID, id, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[AccessLog]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AccessLog])
	return httpx.NewList(items, page, func(l AccessLog) identity.ID { return l.ID }), err
}

// maskEmail mostra só o suficiente para a pessoa reconhecer o próprio endereço.
func maskEmail(e string) string {
	at := strings.LastIndex(e, "@")
	first := []rune(e[:at])[:1]
	return string(first) + "•••" + e[at:]
}

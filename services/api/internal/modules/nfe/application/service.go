// Package application cuida do certificado da empresa e da busca automática das
// NF-e emitidas contra ela.
package application

import (
	"context"
	"crypto/x509"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	notes "notax/api/internal/modules/nfce/application"
	"notax/api/internal/modules/nfe/certificate"
	"notax/api/internal/modules/nfe/sefaz"
	"notax/api/internal/settings"
)

var ruleCertificate = ratelimit.Rule{Name: "nfe-certificate", Limit: 10, Window: 10 * time.Minute}

// Intervals são as frequências oferecidas, em horas. A SEFAZ não aceita menos de uma.
var Intervals = []int{1, 3, 6, 12, 24}

// SEFAZ é o acesso aos serviços nacionais.
type SEFAZ interface {
	Distribute(ctx context.Context, c certificate.Certificate, uf string, nsu int64) (sefaz.Batch, error)
	Acknowledge(ctx context.Context, c certificate.Certificate, keys []string) (map[string]sefaz.EventResult, error)
}

type Importer interface {
	ImportDistributed(ctx context.Context, a notes.Actor, cnpj string, data []byte) (key, outcome string, err error)
}

type Service struct {
	pool     *pgxpool.Pool
	limiter  *ratelimit.Limiter
	importer Importer
	sefaz    SEFAZ
	secret   string
	roots    *x509.CertPool
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, importer Importer, s SEFAZ, secret string, roots *x509.CertPool) *Service {
	return &Service{pool, limiter, importer, s, secret, roots}
}

type Certificate struct {
	CNPJ       string    `json:"cnpj"`
	Holder     string    `json:"holder"`
	ValidFrom  time.Time `json:"validFrom"`
	ValidUntil time.Time `json:"validUntil"`
}

type Distribution struct {
	Available     bool         `json:"available"` // ligada nesta instalação
	Certificate   *Certificate `json:"certificate"`
	Enabled       bool         `json:"enabled"`
	IntervalHours int          `json:"intervalHours"`
	Acknowledge   bool         `json:"acknowledge"`
	Running       bool         `json:"running"` // em andamento ou prestes a começar
	NextRunAt     *time.Time   `json:"nextRunAt"`
	AllowedAt     *time.Time   `json:"allowedAt"` // nulo quando já é possível buscar
	LastRunAt     *time.Time   `json:"lastRunAt"`
	LastStatus    *string      `json:"lastStatus"`
	LastMessage   *string      `json:"lastMessage"`
	LastImported  int          `json:"lastImported"`
	PendingCount  int          `json:"pendingCount"`
}

func (s *Service) require(ctx context.Context, a notes.Actor) error {
	_, err := authorization.Require(ctx, s.pool, a.UserID, a.WorkspaceID, authorization.WorkspaceUpdate)
	return err
}

func (s *Service) Get(ctx context.Context, a notes.Actor) (Distribution, error) {
	if err := s.require(ctx, a); err != nil {
		return Distribution{}, err
	}
	return get(ctx, s.pool, a.WorkspaceID)
}

func get(ctx context.Context, q database.Querier, ws identity.ID) (Distribution, error) {
	d := Distribution{IntervalHours: 6}
	var err error
	if d.Available, err = settings.Bool(ctx, q, settings.NFeDistribution); err != nil {
		return d, err
	}
	var c Certificate
	err = q.QueryRow(ctx, `SELECT cnpj, holder, valid_from, valid_until FROM nfe_certificates WHERE workspace_id = $1`, ws).
		Scan(&c.CNPJ, &c.Holder, &c.ValidFrom, &c.ValidUntil)
	if err == nil {
		d.Certificate = &c
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return d, err
	}
	err = q.QueryRow(ctx, `
		SELECT enabled, interval_hours, acknowledge, COALESCE(locked_until > now() OR next_run_at <= now(), false),
		       next_run_at, CASE WHEN allowed_at > now() THEN allowed_at END, last_run_at, last_status, last_message, last_imported,
		       (SELECT count(*) FROM nfe_pending p WHERE p.workspace_id = d.workspace_id AND p.status <> 'cancelled')
		FROM nfe_distributions d WHERE workspace_id = $1`, ws).
		Scan(&d.Enabled, &d.IntervalHours, &d.Acknowledge, &d.Running, &d.NextRunAt, &d.AllowedAt, &d.LastRunAt,
			&d.LastStatus, &d.LastMessage, &d.LastImported, &d.PendingCount)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	d.Running = d.Running && d.Available && d.Certificate != nil
	return d, err
}

// AuthorizeCertificate permite recusar o envio antes de ler o arquivo.
func (s *Service) AuthorizeCertificate(ctx context.Context, a notes.Actor) error {
	if err := s.require(ctx, a); err != nil {
		return err
	}
	return s.limiter.Allow(ctx, ruleCertificate, a.UserID.String())
}

func (s *Service) SetCertificate(ctx context.Context, a notes.Actor, file []byte, password string) (Distribution, error) {
	c, err := certificate.Parse(ctx, file, password, s.roots, time.Now())
	if err != nil {
		return Distribution{}, err
	}
	sealed, err := c.Seal(s.secret, a.WorkspaceID.String())
	if err != nil {
		return Distribution{}, err
	}
	return s.change(ctx, a, "certificate.added", map[string]any{"cnpj": c.CNPJ, "validUntil": c.Leaf.NotAfter}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO nfe_certificates (id, workspace_id, cnpj, holder, valid_from, valid_until, sealed, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (workspace_id) DO UPDATE SET cnpj = excluded.cnpj, holder = excluded.holder, valid_from = excluded.valid_from,
			       valid_until = excluded.valid_until, sealed = excluded.sealed, created_by = excluded.created_by, created_at = now()`,
			identity.New(), a.WorkspaceID, c.CNPJ, c.Holder, c.Leaf.NotBefore, c.Leaf.NotAfter, sealed, a.UserID); err != nil {
			if database.IsUniqueViolation(err, "nfe_certificates_cnpj_key") {
				return apperr.New(apperr.KindConflict, "CNPJ_IN_USE", "O certificado deste CNPJ já está em outro workspace. A SEFAZ limita as consultas por empresa, então ele só pode ficar em um.")
			}
			return err
		}
		// Com outra empresa, a busca recomeça do zero e desligada.
		tag, err := tx.Exec(ctx, `
			INSERT INTO nfe_distributions AS d (id, workspace_id, cnpj, updated_by) VALUES ($1, $2, $3, $4)
			ON CONFLICT (workspace_id) DO UPDATE SET cnpj = excluded.cnpj, enabled = false, acknowledge = false, last_nsu = 0,
			       next_run_at = NULL, allowed_at = NULL, locked_until = NULL, last_run_at = NULL, last_status = NULL,
			       last_message = NULL, last_imported = 0, updated_by = excluded.updated_by, updated_at = now()
			WHERE d.cnpj <> excluded.cnpj`, identity.New(), a.WorkspaceID, c.CNPJ, a.UserID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM nfe_pending WHERE workspace_id = $1`, a.WorkspaceID)
		return err
	})
}

// RemoveCertificate mantém o ponto em que a busca parou: se o certificado
// voltar, ela continua dali, sem repetir consultas.
func (s *Service) RemoveCertificate(ctx context.Context, a notes.Actor) (Distribution, error) {
	if err := s.require(ctx, a); err != nil {
		return Distribution{}, err
	}
	return s.change(ctx, a, "certificate.removed", nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM nfe_certificates WHERE workspace_id = $1`, a.WorkspaceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound()
		}
		_, err = tx.Exec(ctx, `UPDATE nfe_distributions SET enabled = false, next_run_at = NULL, updated_at = now() WHERE workspace_id = $1`, a.WorkspaceID)
		return err
	})
}

type Options struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"intervalHours"`
	Acknowledge   bool `json:"acknowledge"`
}

func (s *Service) Configure(ctx context.Context, a notes.Actor, in Options) (Distribution, error) {
	if err := s.require(ctx, a); err != nil {
		return Distribution{}, err
	}
	if !slices.Contains(Intervals, in.IntervalHours) {
		return Distribution{}, apperr.Validation(map[string]string{"intervalHours": "Use 1, 3, 6, 12 ou 24 horas."})
	}
	return s.change(ctx, a, "distribution.updated", map[string]any{"enabled": in.Enabled, "intervalHours": in.IntervalHours, "acknowledge": in.Acknowledge}, func(tx pgx.Tx) error {
		if err := usable(ctx, tx, a.WorkspaceID); err != nil && in.Enabled {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE nfe_distributions SET enabled = $2, interval_hours = $3, acknowledge = $4, updated_by = $5, updated_at = now(),
			       next_run_at = CASE WHEN $2 THEN GREATEST(allowed_at, now(), CASE WHEN enabled THEN last_run_at + make_interval(hours => $3) END) END
			WHERE workspace_id = $1`, a.WorkspaceID, in.Enabled, in.IntervalHours, in.Acknowledge, a.UserID)
		if err == nil && tag.RowsAffected() == 0 {
			err = certificateRequired()
		}
		return err
	})
}

// Run antecipa a próxima busca. Funciona também com a busca automática
// desligada, para conferir o certificado antes de ligá-la.
func (s *Service) Run(ctx context.Context, a notes.Actor) (Distribution, error) {
	if err := s.require(ctx, a); err != nil {
		return Distribution{}, err
	}
	return s.change(ctx, a, "distribution.requested", nil, func(tx pgx.Tx) error {
		if on, err := settings.Bool(ctx, tx, settings.NFeDistribution); err != nil {
			return err
		} else if !on {
			return apperr.New(apperr.KindUnprocessable, "DISTRIBUTION_DISABLED", "A busca automática está desligada nesta instalação.")
		}
		if err := usable(ctx, tx, a.WorkspaceID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE nfe_distributions SET next_run_at = now(), updated_by = $2, updated_at = now()
			WHERE workspace_id = $1 AND (allowed_at IS NULL OR allowed_at <= now())`, a.WorkspaceID, a.UserID)
		if err == nil && tag.RowsAffected() == 0 {
			err = apperr.New(apperr.KindConflict, "TOO_EARLY", "A SEFAZ exige um intervalo de uma hora entre as buscas. Aguarde o horário indicado.")
		}
		return err
	})
}

func certificateRequired() error {
	return apperr.New(apperr.KindUnprocessable, "CERTIFICATE_REQUIRED", "Cadastre o certificado digital da empresa primeiro.")
}

func usable(ctx context.Context, tx pgx.Tx, ws identity.ID) error {
	var expired bool
	err := tx.QueryRow(ctx, `SELECT valid_until < now() FROM nfe_certificates WHERE workspace_id = $1`, ws).Scan(&expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return certificateRequired()
	}
	if err == nil && expired {
		return apperr.New(apperr.KindUnprocessable, "CERTIFICATE_EXPIRED", "O certificado digital venceu. Cadastre o novo.")
	}
	return err
}

func (s *Service) change(ctx context.Context, a notes.Actor, action string, meta map[string]any, f func(pgx.Tx) error) (out Distribution, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := f(tx); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: action,
			EntityType: "workspace", EntityID: a.WorkspaceID, IP: httpx.Info(ctx).IP, Metadata: meta}); err != nil {
			return err
		}
		out, err = get(ctx, tx, a.WorkspaceID)
		return err
	})
	return out, err
}

// Pending é uma nota de que a SEFAZ só entregou o resumo.
type Pending struct {
	ID          identity.ID `json:"id"`
	AccessKey   string      `json:"accessKey"`
	IssuerTaxID string      `json:"issuerTaxId"`
	IssuerName  string      `json:"issuerName"`
	IssueDate   string      `json:"issueDate"`
	TotalAmount string      `json:"totalAmount"`
	Status      string      `json:"status"`
	Message     *string     `json:"message"`
}

func (s *Service) Pending(ctx context.Context, a notes.Actor, page httpx.Page) (httpx.List[Pending], error) {
	if err := s.require(ctx, a); err != nil {
		return httpx.List[Pending]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, access_key, issuer_tax_id, issuer_name, issue_date::text, total_amount::text, status, message
		FROM nfe_pending WHERE workspace_id = $1 AND status <> 'cancelled' AND ($2::text = '' OR id < $2::text) ORDER BY id DESC LIMIT $3`,
		a.WorkspaceID, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Pending]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Pending])
	return httpx.NewList(items, page, func(p Pending) identity.ID { return p.ID }), err
}

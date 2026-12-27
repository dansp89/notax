package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/infrastructure/storage"
)

// maxDocuments limita o trabalho feito em uma única requisição.
const maxDocuments = 5000

var ruleClose = ratelimit.Rule{Name: "period-close", Limit: 20, Window: time.Hour}

type Service struct {
	pool    *pgxpool.Pool
	limiter *ratelimit.Limiter
	files   storage.FileStorage
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, files storage.FileStorage) *Service {
	return &Service{pool: pool, limiter: limiter, files: files}
}

type Actor struct {
	UserID, WorkspaceID identity.ID
	Name                string
}

func (s *Service) require(ctx context.Context, a Actor, p authorization.Permission) error {
	_, err := authorization.Require(ctx, s.pool, a.UserID, a.WorkspaceID, p)
	return err
}

const periodSelect = `
	SELECT p.id, p.competence, p.status, p.closed_at, u.name,
	       (SELECT count(*) FROM fiscal_documents d WHERE d.workspace_id = p.workspace_id AND d.competence = p.competence),
	       (SELECT COALESCE(sum(d.total_amount) FILTER (WHERE d.fiscal_status <> 'cancelled'), 0.00)::text FROM fiscal_documents d WHERE d.workspace_id = p.workspace_id AND d.competence = p.competence),
	       CASE WHEN p.status = 'closed' THEN (
	           SELECT count(*) FROM fiscal_documents d
	           WHERE d.workspace_id = p.workspace_id AND d.competence = p.competence AND NOT EXISTS (
	               SELECT 1 FROM accounting_package_documents pd
	               WHERE pd.document_id = d.id AND pd.document_version = d.version AND pd.package_id = (
	                   SELECT k.id FROM accounting_packages k WHERE k.period_id = p.id ORDER BY k.version DESC LIMIT 1)))
	       ELSE 0 END
	FROM fiscal_periods p LEFT JOIN users u ON u.id = p.closed_by
	WHERE p.workspace_id = $1 `

func (s *Service) Periods(ctx context.Context, a Actor, page httpx.Page) (httpx.List[Period], error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return httpx.List[Period]{}, err
	}
	// Ordena por competência; o cursor é o ULID do último período recebido.
	rows, err := s.pool.Query(ctx, periodSelect+`
		AND ($2::text = '' OR p.competence < (SELECT competence FROM fiscal_periods WHERE workspace_id = $1 AND id = $2::text))
		ORDER BY p.competence DESC LIMIT $3`, a.WorkspaceID, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Period]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Period])
	return httpx.NewList(items, page, func(p Period) identity.ID { return p.ID }), err
}

func getPeriod(ctx context.Context, q database.Querier, ws, id identity.ID) (Period, error) {
	rows, err := q.Query(ctx, periodSelect+`AND p.id = $2`, ws, id)
	if err != nil {
		return Period{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Period])
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperr.NotFound()
	}
	return p, err
}

func (s *Service) Period(ctx context.Context, a Actor, id identity.ID) (Period, error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return Period{}, err
	}
	return getPeriod(ctx, s.pool, a.WorkspaceID, id)
}

var competencePattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// Open devolve o período da competência, criando-o se necessário.
func (s *Service) Open(ctx context.Context, a Actor, competence string) (Period, error) {
	if err := s.require(ctx, a, authorization.AccountingClose); err != nil {
		return Period{}, err
	}
	if !competencePattern.MatchString(competence) || competence < "2006-01" || competence > time.Now().In(manaus).Format("2006-01") {
		return Period{}, apperr.Validation(map[string]string{"competence": "Informe um mês válido, até o atual."})
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO fiscal_periods (id, workspace_id, competence) VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, competence) DO NOTHING`, identity.New(), a.WorkspaceID, competence); err != nil {
		return Period{}, err
	}
	var id identity.ID
	if err := s.pool.QueryRow(ctx, `SELECT id FROM fiscal_periods WHERE workspace_id = $1 AND competence = $2`, a.WorkspaceID, competence).Scan(&id); err != nil {
		return Period{}, err
	}
	return getPeriod(ctx, s.pool, a.WorkspaceID, id)
}

// consistent faz todas as consultas da transação verem o mesmo instante.
var consistent = pgx.TxOptions{IsoLevel: pgx.RepeatableRead}

func (s *Service) Summary(ctx context.Context, a Actor, id identity.ID) (Review, error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return Review{}, err
	}
	var out Review
	err := pgx.BeginTxFunc(ctx, s.pool, consistent, func(tx pgx.Tx) error {
		p, err := getPeriod(ctx, tx, a.WorkspaceID, id)
		if err != nil {
			return err
		}
		out, _, err = review(ctx, tx, a.WorkspaceID, p.Competence)
		return err
	})
	return out, err
}

// review consolida a competência e devolve também as notas, na ordem de emissão.
func review(ctx context.Context, tx pgx.Tx, ws identity.ID, competence string) (Review, []documents.Summary, error) {
	r := Review{Summary: Summary{Competence: competence, Issuers: []Issuer{}, Taxes: []TaxTotal{}, Pending: []PendingCount{}}}
	docs, err := documents.ByCompetence(ctx, tx, ws, competence, maxDocuments+1)
	if err != nil {
		return r, nil, err
	}
	if len(docs) > maxDocuments {
		return r, nil, apperr.New(apperr.KindUnprocessable, "TOO_MANY_DOCUMENTS", "Este mês passa do limite de 5.000 notas por fechamento.")
	}
	counts := map[string]int{}
	for _, d := range docs {
		r.DocumentCount++
		if d.DataSource == documents.SourceXML {
			r.CompleteCount++
		}
		if d.ProcessingStatus == documents.StatusReviewed {
			r.ReviewedCount++
		}
		if d.TotalAmount == nil {
			r.WithoutTotalCount++
		}
		codes := pendencies(d)
		if len(codes) > 0 {
			r.PendingDocumentCount++
		}
		for _, c := range codes {
			counts[c]++
		}
	}
	for code, n := range counts {
		r.Pending = append(r.Pending, PendingCount{code, n})
	}
	slices.SortFunc(r.Pending, func(a, b PendingCount) int {
		if a.DocumentCount != b.DocumentCount {
			return b.DocumentCount - a.DocumentCount
		}
		return compare(a.Code, b.Code)
	})

	// As somas ficam no PostgreSQL, em NUMERIC. Notas canceladas continuam na lista,
	// como pendência, mas não são compras.
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(sum(total_amount) FILTER (WHERE fiscal_status <> 'cancelled'), 0.00)::text,
		       (SELECT count(*) FROM fiscal_document_items i JOIN fiscal_documents x ON x.workspace_id = i.workspace_id AND x.id = i.document_id
		        WHERE x.workspace_id = $1 AND x.competence = $2),
		       encode(sha256(convert_to(COALESCE(string_agg(id || ':' || version, ',' ORDER BY id), ''), 'UTF8')), 'hex')
		FROM fiscal_documents WHERE workspace_id = $1 AND competence = $2`, ws, competence).
		Scan(&r.TotalAmount, &r.ItemCount, &r.Revision); err != nil {
		return r, nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT d.issuer_tax_id,
		       -- O nome vindo da nota prevalece sobre um digitado para o mesmo CNPJ.
		       (array_agg(COALESCE(p.trade_name, p.name) ORDER BY d.data_source IN ('sefaz', 'xml') DESC, d.id DESC) FILTER (WHERE COALESCE(p.trade_name, p.name) IS NOT NULL))[1],
		       count(*), COALESCE(sum(d.total_amount) FILTER (WHERE d.fiscal_status <> 'cancelled'), 0.00)::text
		FROM fiscal_documents d LEFT JOIN fiscal_parties p ON p.document_id = d.id AND p.role = 'issuer'
		WHERE d.workspace_id = $1 AND d.competence = $2
		GROUP BY d.issuer_tax_id ORDER BY sum(d.total_amount) FILTER (WHERE d.fiscal_status <> 'cancelled') DESC NULLS LAST, d.issuer_tax_id`, ws, competence)
	if err != nil {
		return r, nil, err
	}
	if r.Issuers, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Issuer]); err != nil {
		return r, nil, err
	}
	if rows, err = tx.Query(ctx, `
		SELECT t.tax, sum(t.amount)::text
		FROM fiscal_taxes t JOIN fiscal_documents d ON d.workspace_id = t.workspace_id AND d.id = t.document_id
		WHERE d.workspace_id = $1 AND d.competence = $2 AND t.amount IS NOT NULL AND d.fiscal_status <> 'cancelled'
		GROUP BY t.tax ORDER BY t.tax`, ws, competence); err != nil {
		return r, nil, err
	}
	r.Taxes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxTotal])
	return r, docs, err
}

func compare(a, b string) int {
	if a < b {
		return -1
	}
	return 1
}

type CloseInput struct {
	Revision           string `json:"revision"`
	AcknowledgePending bool   `json:"acknowledgePending"`
}

func changed() error {
	return apperr.New(apperr.KindConflict, "PERIOD_CHANGED", "As notas deste mês mudaram. Confira o resumo novamente.")
}

// Close confirma o fechamento e grava o pacote na mesma transação: não existe
// competência fechada sem pacote.
func (s *Service) Close(ctx context.Context, a Actor, id identity.ID, in CloseInput) (Period, error) {
	if err := s.require(ctx, a, authorization.AccountingClose); err != nil {
		return Period{}, err
	}
	if err := s.limiter.Allow(ctx, ruleClose, a.UserID.String()); err != nil {
		return Period{}, err
	}
	var out Period
	key, stored, ready := "", false, false
	err := pgx.BeginTxFunc(ctx, s.pool, consistent, func(tx pgx.Tx) error {
		var competence, status, workspace string
		err := tx.QueryRow(ctx, `
			SELECT p.competence, p.status, w.name FROM fiscal_periods p JOIN workspaces w ON w.id = p.workspace_id
			WHERE p.workspace_id = $1 AND p.id = $2 FOR UPDATE OF p`, a.WorkspaceID, id).Scan(&competence, &status, &workspace)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if status == StatusClosed {
			return apperr.New(apperr.KindConflict, "PERIOD_CLOSED", "Este mês já está fechado.")
		}
		r, docs, err := review(ctx, tx, a.WorkspaceID, competence)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return apperr.New(apperr.KindUnprocessable, "PERIOD_EMPTY", "Este mês não tem notas para fechar.")
		}
		if in.Revision != r.Revision {
			return changed()
		}
		if r.PendingDocumentCount > 0 && !in.AcknowledgePending {
			return apperr.New(apperr.KindUnprocessable, "PENDING_DOCUMENTS", "Há notas com pendências. Confirme que deseja fechar assim mesmo.")
		}

		b := &builder{ctx: ctx, tx: tx, files: s.files, docs: docs, meta: manifest{
			Format: "notax-accounting-package", FormatVersion: 2, PackageID: identity.New(), Competence: competence,
			Workspace: manifestWorkspace{ID: a.WorkspaceID, Name: workspace}, GeneratedBy: a.Name, GeneratedAt: time.Now().UTC().Truncate(time.Second), Summary: r.Summary}}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version), 0) + 1 FROM accounting_packages WHERE period_id = $1`, id).Scan(&b.meta.Version); err != nil {
			return err
		}
		if b.pdf, err = LoadPDFOptions(ctx, tx, a.WorkspaceID); err != nil {
			return err
		}
		key = a.WorkspaceID.String() + "/packages/" + b.meta.PackageID.String() + ".zip"
		size, sum, err := store(ctx, s.files, key, b.write)
		if err != nil {
			return err
		}
		stored = true
		if _, err := tx.Exec(ctx, `
			INSERT INTO accounting_packages (id, workspace_id, period_id, version, storage_key, size_bytes, sha256, summary, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			b.meta.PackageID, a.WorkspaceID, id, b.meta.Version, key, size, sum, r.Summary, a.UserID, b.meta.GeneratedAt); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for i, d := range b.versions {
			batch.Queue(`INSERT INTO accounting_package_documents (id, workspace_id, package_id, document_id, document_version, position, snapshot) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				identity.New(), a.WorkspaceID, b.meta.PackageID, d.id, d.version, i+1, d.snapshot)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE fiscal_periods SET status = 'closed', closed_at = $2, closed_by = $3 WHERE id = $1`, id, b.meta.GeneratedAt, a.UserID); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "period.closed", EntityType: "fiscal_period",
			EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"competence": competence, "packageVersion": b.meta.Version, "documentCount": r.DocumentCount, "pendingDocumentCount": r.PendingDocumentCount}}); err != nil {
			return err
		}
		out, err = getPeriod(ctx, tx, a.WorkspaceID, id)
		ready = err == nil
		return err
	})
	// Se a falha ocorreu no COMMIT, o resultado é incerto e o arquivo é mantido.
	if stored && !ready {
		if delErr := s.files.Delete(context.WithoutCancel(ctx), key); delErr != nil {
			slog.WarnContext(ctx, "arquivo órfão no storage", "key", key, "error", delErr)
		}
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "40001" { // outra pessoa fechou ou reabriu ao mesmo tempo
		return Period{}, changed()
	}
	return out, err
}

// Reopen libera correções. Os pacotes já gerados permanecem como estão, e o
// próximo fechamento cria uma nova versão.
func (s *Service) Reopen(ctx context.Context, a Actor, id identity.ID) (Period, error) {
	if err := s.require(ctx, a, authorization.AccountingClose); err != nil {
		return Period{}, err
	}
	var out Period
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var competence, status string
		err := tx.QueryRow(ctx, `SELECT competence, status FROM fiscal_periods WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, a.WorkspaceID, id).Scan(&competence, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if status == StatusOpen {
			return apperr.New(apperr.KindConflict, "PERIOD_OPEN", "Este mês já está aberto.")
		}
		if _, err := tx.Exec(ctx, `UPDATE fiscal_periods SET status = 'open', closed_at = NULL, closed_by = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "period.reopened", EntityType: "fiscal_period",
			EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"competence": competence}}); err != nil {
			return err
		}
		out, err = getPeriod(ctx, tx, a.WorkspaceID, id)
		return err
	})
	return out, err
}

const packageSelect = `
	SELECT k.id, k.period_id, p.competence, k.version, k.size_bytes, encode(k.sha256, 'hex'), k.summary, u.name, k.created_at, w.name
	FROM accounting_packages k JOIN fiscal_periods p ON p.id = k.period_id JOIN workspaces w ON w.id = k.workspace_id LEFT JOIN users u ON u.id = k.created_by
	WHERE k.workspace_id = $1 `

func (s *Service) Packages(ctx context.Context, a Actor, periodID string, page httpx.Page) (httpx.List[Package], error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return httpx.List[Package]{}, err
	}
	if periodID != "" {
		if _, err := identity.Parse(periodID); err != nil {
			return httpx.List[Package]{}, apperr.Validation(map[string]string{"periodId": "Identificador inválido."})
		}
	}
	rows, err := s.pool.Query(ctx, packageSelect+`AND ($2::text = '' OR k.period_id = $2) AND ($3::text = '' OR k.id < $3::text)
		ORDER BY k.id DESC LIMIT $4`, a.WorkspaceID, periodID, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Package]{}, err
	}
	items, err := pgx.CollectRows(rows, scanPackage)
	return httpx.NewList(items, page, func(p Package) identity.ID { return p.ID }), err
}

func (s *Service) Package(ctx context.Context, a Actor, id identity.ID) (Package, error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return Package{}, err
	}
	return s.getPackage(ctx, a.WorkspaceID, id)
}

func (s *Service) getPackage(ctx context.Context, ws, id identity.ID) (Package, error) {
	rows, err := s.pool.Query(ctx, packageSelect+`AND k.id = $2`, ws, id)
	if err != nil {
		return Package{}, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanPackage)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperr.NotFound()
	}
	return p, err
}

// Download entrega o ZIP, no formato pedido, a um membro do workspace e registra na auditoria.
func (s *Service) Download(ctx context.Context, a Actor, id identity.ID, format Format) (Package, io.ReadCloser, error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return Package{}, nil, err
	}
	p, r, err := s.OpenPackage(ctx, a.WorkspaceID, id)
	if err != nil {
		return p, nil, err
	}
	if r, p.Size, err = format.open(r, p.Size); err != nil {
		return p, nil, err
	}
	p.FileName = format.fileName(p.FileName)
	if err := audit.Record(ctx, s.pool, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "package.downloaded", EntityType: "accounting_package",
		EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"competence": p.Competence, "packageVersion": p.Version, "format": format}}); err != nil {
		r.Close()
		return p, nil, err
	}
	return p, r, nil
}

// OpenPackage confere o hash do ZIP inteiro antes de entregá-lo. Não verifica
// permissões: quem chama já decidiu que o leitor tem acesso ao pacote.
func (s *Service) OpenPackage(ctx context.Context, ws, id identity.ID) (Package, io.ReadCloser, error) {
	p, err := s.getPackage(ctx, ws, id)
	if err != nil {
		return p, nil, err
	}
	var key string
	if err := s.pool.QueryRow(ctx, `SELECT storage_key FROM accounting_packages WHERE id = $1`, id).Scan(&key); err != nil {
		return p, nil, err
	}
	check, err := s.files.Open(ctx, key)
	if err != nil {
		return p, nil, err
	}
	h := sha256.New()
	_, err = io.Copy(h, check)
	if err = errors.Join(err, check.Close()); err != nil {
		return p, nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != p.SHA256 {
		return p, nil, fmt.Errorf("integridade do pacote %s violada", id)
	}
	r, err := s.files.Open(ctx, key)
	return p, r, err
}

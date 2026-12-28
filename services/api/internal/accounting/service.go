package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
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
	"notax/api/internal/settings"
)

var (
	ruleClose    = ratelimit.Rule{Name: "period-close", Limit: 20, Window: time.Hour, Setting: settings.LimitClosings}
	ruleDownload = ratelimit.Rule{Name: "package-download", Limit: 120, Window: time.Hour, Setting: settings.LimitDownloads}
	rulePeriods  = ratelimit.Rule{Name: "period-list", Limit: 240, Window: time.Minute, Setting: settings.LimitSearches}
)

type Service struct {
	pool    *pgxpool.Pool
	limiter *ratelimit.Limiter
	files   storage.FileStorage
	render  chan struct{} // vagas para gerar PDF, divididas entre os fechamentos em andamento
	hashing chan struct{} // pacotes conferidos ao mesmo tempo, antes de cada download
	metrics *ratelimit.Gate
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, files storage.FileStorage) *Service {
	// Metade dos núcleos fica livre para o resto da API.
	return &Service{pool: pool, limiter: limiter, files: files, render: make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2)), hashing: make(chan struct{}, 4), metrics: ratelimit.NewGate(4, 2)}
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
	       ELSE 0 END, p.closing_done, p.closing_error
	FROM fiscal_periods p LEFT JOIN users u ON u.id = p.closed_by
	WHERE p.workspace_id = $1 `

func (s *Service) Periods(ctx context.Context, a Actor, page httpx.Page) (httpx.List[Period], error) {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return httpx.List[Period]{}, err
	}
	if err := s.limiter.Allow(ctx, rulePeriods, a.UserID.String()); err != nil {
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
		out, err = review(ctx, tx, a.WorkspaceID, p.Competence)
		return err
	})
	return out, err
}

// review consolida a competência.
func review(ctx context.Context, tx pgx.Tx, ws identity.ID, competence string) (Review, error) {
	r := Review{Summary: Summary{Competence: competence, Issuers: []Issuer{}, Taxes: []TaxTotal{}, Pending: []PendingCount{}}}
	counts := map[string]int{}
	err := documents.EachByCompetence(ctx, tx, ws, competence, func(d documents.Summary) {
		r.DocumentCount++
		if d.HasContent() {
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
	})
	if err != nil {
		return r, err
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
		return r, err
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
		return r, err
	}
	if r.Issuers, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Issuer]); err != nil {
		return r, err
	}
	if rows, err = tx.Query(ctx, `
		SELECT t.tax, sum(t.amount)::text
		FROM fiscal_taxes t JOIN fiscal_documents d ON d.workspace_id = t.workspace_id AND d.id = t.document_id
		WHERE d.workspace_id = $1 AND d.competence = $2 AND t.amount IS NOT NULL AND d.fiscal_status <> 'cancelled'
		GROUP BY t.tax ORDER BY t.tax`, ws, competence); err != nil {
		return r, err
	}
	r.Taxes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxTotal])
	return r, err
}

func compare(a, b string) int {
	if a < b {
		return -1
	}
	return 1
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
	if err := s.limiter.Allow(ctx, ruleDownload, a.UserID.String()); err != nil {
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
	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return p, nil, ctx.Err()
	}
	check, err := s.files.Open(ctx, key)
	if err != nil {
		<-s.hashing
		return p, nil, err
	}
	h := sha256.New()
	_, err = io.Copy(h, check)
	<-s.hashing
	if err = errors.Join(err, check.Close()); err != nil {
		return p, nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != p.SHA256 {
		return p, nil, fmt.Errorf("integridade do pacote %s violada", id)
	}
	r, err := s.files.Open(ctx, key)
	return p, r, err
}

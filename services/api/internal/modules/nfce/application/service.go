// Package application coordena a captura e a consulta de NFC-e.
package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/idempotency"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/infrastructure/storage"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/modules/nfce/infrastructure/uf"
	"notax/api/internal/quota"
	"notax/api/internal/settings"
)

const (
	MaxBatch    = 50
	MaxFileSize = 2 << 20

	listTimeout = 10 * time.Second
)

var (
	ruleCapture = ratelimit.Rule{Name: "nfce-capture", Limit: 120, Window: time.Minute, Setting: settings.LimitCaptures}
	ruleImport  = ratelimit.Rule{Name: "nfce-import", Limit: 30, Window: time.Minute, Setting: settings.LimitImports}
	rulePDF     = ratelimit.Rule{Name: "nfce-pdf", Limit: 120, Window: time.Minute}
	ruleLookup  = ratelimit.Rule{Name: "nfce-lookup", Limit: 10, Window: time.Minute, Setting: settings.LimitLookups}
	ruleList    = ratelimit.Rule{Name: "nfce-list", Limit: 240, Window: time.Minute, Setting: settings.LimitSearches}
)

type Service struct {
	pool    *pgxpool.Pool
	limiter *ratelimit.Limiter
	files   storage.FileStorage
	pages   PageFetcher
	photos  PhotoReader
	parsing chan struct{} // limita quantos arquivos são lidos ao mesmo tempo
	lists   *ratelimit.Gate
	roots   *x509.CertPool // autoridades das assinaturas; nulo: ICP-Brasil
}

func NewService(pool *pgxpool.Pool, limiter *ratelimit.Limiter, files storage.FileStorage, pages PageFetcher, photos PhotoReader, roots *x509.CertPool) *Service {
	return &Service{pool: pool, limiter: limiter, files: files, pages: pages, photos: photos, parsing: make(chan struct{}, 4),
		lists: ratelimit.NewGate(6, 2), roots: roots}
}

// Actor identifica quem opera e em qual workspace.
type Actor struct {
	UserID, WorkspaceID identity.ID
}

type CaptureInput struct {
	Type  string `json:"type"` // access_key ou qr_code
	Value string `json:"value"`
}

type Result struct {
	Outcome  string            `json:"outcome"`
	Document documents.Summary `json:"document"`
}

// authorize verifica a permissão e devolve as UFs habilitadas para o workspace.
func (s *Service) authorize(ctx context.Context, a Actor, perm authorization.Permission) ([]string, error) {
	if _, err := authorization.Require(ctx, s.pool, a.UserID, a.WorkspaceID, perm); err != nil {
		return nil, err
	}
	var cfg struct {
		UFs []string `json:"ufs"`
	}
	enabled, err := settings.Module(ctx, s.pool, "nfce", a.WorkspaceID, &cfg)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, apperr.New(apperr.KindForbidden, "MODULE_DISABLED", "O módulo de NFC-e está desativado.")
	}
	return cfg.UFs, nil
}

func adapterFor(key domain.AccessKey, enabled []string) (uf.Adapter, error) {
	adapter, ok := uf.For(key.UF())
	if !ok || !slices.Contains(enabled, key.UF()) {
		return nil, apperr.New(apperr.KindUnprocessable, "UF_NOT_SUPPORTED", "Por enquanto, o NotaX atende somente notas do Amazonas.")
	}
	return adapter, nil
}

func (s *Service) Capture(ctx context.Context, a Actor, idempotencyKey string, in CaptureInput) (Result, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return Result{}, err
	}
	if err := s.limiter.Allow(ctx, ruleCapture, a.UserID.String()); err != nil {
		return Result{}, err
	}
	return s.capture(ctx, a, ufs, idempotencyKey, in)
}

type BatchItem struct {
	ID identity.ID `json:"id"` // gerado no dispositivo; torna cada item idempotente
	CaptureInput
}

type ItemError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type BatchResult struct {
	ID identity.ID `json:"id"`
	*Result
	Error *ItemError `json:"error,omitempty"`
}

// CaptureBatch processa cada item de forma independente: a falha de um não afeta os demais.
func (s *Service) CaptureBatch(ctx context.Context, a Actor, items []BatchItem) ([]BatchResult, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > MaxBatch {
		return nil, apperr.Validation(map[string]string{"items": "Envie de 1 a 50 capturas."})
	}
	for _, i := range items {
		if _, err := identity.Parse(i.ID.String()); err != nil {
			return nil, apperr.Validation(map[string]string{"items": "Cada captura precisa de um id ULID."})
		}
	}
	if err := s.limiter.Allow(ctx, ruleImport, a.UserID.String()); err != nil {
		return nil, err
	}
	out := make([]BatchResult, 0, len(items))
	for _, i := range items {
		res, err := s.capture(ctx, a, ufs, i.ID.String(), i.CaptureInput)
		br := BatchResult{ID: i.ID}
		if err == nil {
			br.Result = &res
		} else if br.Error, err = itemError(err); err != nil {
			return nil, err
		}
		out = append(out, br)
	}
	return out, nil
}

// itemError converte erros esperados; falhas internas interrompem o lote.
func itemError(err error) (*ItemError, error) {
	var e *apperr.Error
	if !errors.As(err, &e) {
		return nil, err
	}
	return &ItemError{Code: e.Code, Message: e.Message}, nil
}

func (s *Service) capture(ctx context.Context, a Actor, ufs []string, idempotencyKey string, in CaptureInput) (Result, error) {
	id, source, params, err := identify(in, ufs)
	if err != nil {
		return Result{}, err
	}
	scope := idempotency.Scope{WorkspaceID: a.WorkspaceID, UserID: a.UserID, Operation: "nfce.capture", Key: idempotencyKey}
	return idempotency.Run(ctx, s.pool, scope, in, func(tx pgx.Tx) (Result, error) {
		return s.register(ctx, tx, a, id, source, params)
	})
}

// register grava a captura. Com params, também agenda a consulta à SEFAZ.
func (s *Service) register(ctx context.Context, tx pgx.Tx, a Actor, id documents.Identification, source map[string]any, params string) (Result, error) {
	doc, created, err := documents.CreateIfAbsent(ctx, tx, a.WorkspaceID, a.UserID, id)
	if err != nil {
		return Result{}, err
	}
	outcome := documents.OutcomeDuplicate
	switch {
	case created:
		outcome = documents.OutcomeCreated
	case doc.DataSource == documents.SourceAccessKey && id.IssueDate != nil:
		if err := documents.AddQRCodeData(ctx, tx, a.WorkspaceID, doc.ID, id); err != nil {
			return Result{}, err
		}
		outcome = documents.OutcomeCompleted
	}
	if params != "" {
		if err := requestLookup(ctx, tx, a, doc.ID, params); err != nil {
			return Result{}, err
		}
	}
	return s.finish(ctx, tx, a, doc.ID, id.Source, outcome, source)
}

// identify obtém os dados da chave ou do QR Code, sem consultar a SEFAZ. params
// é o que permite a consulta posterior: o conteúdo do QR Code ou, sem ele, a chave.
func identify(in CaptureInput, ufs []string) (id documents.Identification, source map[string]any, params string, err error) {
	var key domain.AccessKey
	id = documents.Identification{Source: in.Type}
	source = map[string]any{}
	switch in.Type {
	case documents.SourceAccessKey:
		k, err := domain.ParseAccessKey(in.Value)
		if err != nil {
			return id, nil, "", err
		}
		if _, err := adapterFor(k, ufs); err != nil {
			return id, nil, "", err
		}
		key, params = k, string(k)
	case documents.SourceQRCode:
		q, err := domain.ParseQRCode(in.Value)
		if err != nil {
			return id, nil, "", err
		}
		adapter, err := adapterFor(q.Key, ufs)
		if err != nil {
			return id, nil, "", err
		}
		if err := adapter.CheckQRCode(q); err != nil {
			return id, nil, "", err
		}
		key, params = q.Key, q.Params
		source["host"], source["qrCodeVersion"] = q.Host, q.Version
		if q.IssueDate != "" {
			id.IssueDate, id.Total = &q.IssueDate, &q.Total
		}
	default:
		return id, nil, "", apperr.Validation(map[string]string{"type": "Use access_key ou qr_code."})
	}
	id.Model, id.AccessKey, id.UF = domain.Model, string(key), key.UF()
	id.Series, id.Number = key.Series(), key.Number()
	id.IssuerTaxID, id.Competence = key.IssuerTaxID(), key.Competence()
	return id, source, params, nil
}

func (s *Service) finish(ctx context.Context, tx pgx.Tx, a Actor, docID identity.ID, method, outcome string, source map[string]any) (Result, error) {
	if err := documents.RecordCapture(ctx, tx, a.WorkspaceID, a.UserID, docID, method, outcome, source); err != nil {
		return Result{}, err
	}
	if outcome != documents.OutcomeDuplicate {
		if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "document." + outcome,
			EntityType: "fiscal_document", EntityID: docID, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"method": method}}); err != nil {
			return Result{}, err
		}
	}
	doc, err := documents.GetSummary(ctx, tx, a.WorkspaceID, docID)
	return Result{Outcome: outcome, Document: doc}, err
}

type Upload struct {
	Name string
	Data []byte
	Err  error // problema já detectado na leitura do envio
}

type ImportResult struct {
	FileName string `json:"fileName"`
	*Result
	Error *ItemError `json:"error,omitempty"`
}

// AuthorizeImport permite recusar o envio antes de ler os arquivos.
func (s *Service) AuthorizeImport(ctx context.Context, a Actor) ([]string, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return nil, err
	}
	if err := s.limiter.Allow(ctx, ruleImport, a.UserID.String()); err != nil {
		return nil, err
	}
	return ufs, quota.Check(ctx, s.pool, a.UserID)
}

// ImportXML é naturalmente idempotente: a chave de acesso identifica o documento
// e o hash identifica o arquivo.
func (s *Service) ImportXML(ctx context.Context, a Actor, ufs []string, u Upload) (ImportResult, error) {
	out := ImportResult{FileName: cleanName(u.Name)}
	res, err := s.importXML(ctx, a, ufs, out.FileName, u)
	if err == nil {
		out.Result = &res
		return out, nil
	}
	out.Error, err = itemError(err)
	return out, err
}

func (s *Service) importXML(ctx context.Context, a Actor, ufs []string, name string, u Upload) (res Result, err error) {
	if u.Err != nil {
		return res, u.Err
	}
	select {
	case s.parsing <- struct{}{}:
	case <-ctx.Done():
		return res, ctx.Err()
	}
	id, content, err := domain.ParseXML(u.Data)
	if err == nil {
		content.SignatureVerified = domain.SignedByIssuer(u.Data, id.IssuerTaxID, *content.IssuedAt, s.roots)
	}
	<-s.parsing
	if err != nil {
		return res, err
	}
	if _, err := adapterFor(domain.AccessKey(id.AccessKey), ufs); err != nil {
		return res, err
	}
	return s.store(ctx, a, id, content, name, u.Data, map[string]any{})
}

// OutcomeOtherRecipient: a nota não é uma compra da empresa, que pode ser só
// transportadora, por exemplo.
const OutcomeOtherRecipient = "other_recipient"

// ImportDistributed grava uma NF-e entregue pela SEFAZ à empresa.
func (s *Service) ImportDistributed(ctx context.Context, a Actor, cnpj string, data []byte) (key, outcome string, err error) {
	id, content, err := domain.ParseNFe(data)
	if err != nil {
		return "", "", err
	}
	if !slices.ContainsFunc(content.Parties, func(p documents.Party) bool {
		return p.Role == documents.RoleRecipient && p.TaxID != nil && *p.TaxID == cnpj
	}) {
		return id.AccessKey, OutcomeOtherRecipient, nil
	}
	content.SignatureVerified = domain.SignedByIssuer(data, id.IssuerTaxID, *content.IssuedAt, s.roots)
	res, err := s.store(ctx, a, id, content, "NFe"+id.AccessKey+".xml", data, map[string]any{"origin": "distribution"})
	return id.AccessKey, res.Outcome, err
}

func (s *Service) store(ctx context.Context, a Actor, id documents.Identification, content documents.Content, name string, data []byte, source map[string]any) (res Result, err error) {
	sum := sha256.Sum256(data)
	file := documents.File{ID: identity.New(), OriginalName: name, MediaType: "application/xml", Size: int64(len(data)), SHA256: sum[:]}
	file.StorageKey = a.WorkspaceID.String() + "/" + file.ID.String() + ".xml"

	stored, ready := false, false
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, created, err := documents.CreateIfAbsent(ctx, tx, a.WorkspaceID, a.UserID, id)
		if err != nil {
			return err
		}
		outcome := documents.OutcomeDuplicate
		sameSignature := doc.SignatureDigest != nil && *doc.SignatureDigest == content.SignatureValue
		switch {
		// Um arquivo com a assinatura conferida também substitui outro sem ela.
		case created || doc.DataSource != documents.SourceXML || (content.SignatureVerified && !doc.SignatureVerified):
			if !created && doc.DataSource == documents.SourceSEFAZ {
				if !content.SignatureVerified {
					return apperr.New(apperr.KindUnprocessable, "XML_NOT_SIGNED", "Esta nota já tem os dados da SEFAZ, e o arquivo não traz a assinatura digital válida de quem a emitiu. Nada foi alterado.")
				}
				if differs, err := documents.Differs(ctx, tx, a.WorkspaceID, doc.ID, id, content); err != nil {
					return err
				} else if differs {
					return apperr.New(apperr.KindUnprocessable, "XML_SEFAZ_MISMATCH", "O valor, a data ou o protocolo do arquivo não é o que a SEFAZ informou para esta nota. Nada foi alterado.")
				}
			}
			if err := documents.Fill(ctx, tx, a.WorkspaceID, doc.ID, id, content); err != nil {
				return err
			}
			outcome = documents.OutcomeCompleted
			if len(doc.ManualFields) > 0 {
				source["replacedManualFields"] = doc.ManualFields
			}
			if created {
				outcome = documents.OutcomeCreated
			}
		case doc.FiscalStatus == documents.FiscalUnknown && content.Authorization != nil && sameSignature:
			// Mesma nota, agora acompanhada do protocolo de autorização.
			outcome = documents.OutcomeCompleted
		}
		if outcome != documents.OutcomeDuplicate {
			if content.Authorization != nil {
				if err := documents.Authorize(ctx, tx, a.WorkspaceID, doc.ID, *content.Authorization); err != nil {
					return err
				}
			}
			if _, err := documents.AddFile(ctx, tx, a.WorkspaceID, a.UserID, doc.ID, file); err != nil {
				return err
			}
			if err := s.files.Put(ctx, file.StorageKey, bytes.NewReader(data)); err != nil {
				return err
			}
			stored = true
		}
		res, err = s.finish(ctx, tx, a, doc.ID, documents.SourceXML, outcome, source)
		ready = err == nil
		return err
	})
	// Se a falha ocorreu no COMMIT, o resultado é incerto: melhor um arquivo sem
	// registro do que um registro sem arquivo.
	if stored && !ready {
		if delErr := s.files.Delete(context.WithoutCancel(ctx), file.StorageKey); delErr != nil {
			slog.WarnContext(ctx, "arquivo órfão no storage", "key", file.StorageKey, "error", delErr)
		}
	}
	return res, err
}

func cleanName(name string) string {
	name = strings.ToValidUTF8(name[strings.LastIndexAny(name, `/\`)+1:], "")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if rs := []rune(name); len(rs) > 200 {
		name = string(rs[:200])
	}
	if name == "" {
		return "documento.xml"
	}
	return name
}

var competencePattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func (s *Service) List(ctx context.Context, a Actor, f documents.Filter, page httpx.Page) (httpx.List[documents.Summary], error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsRead); err != nil {
		return httpx.List[documents.Summary]{}, err
	}
	f, err := checkFilter(f)
	if err != nil {
		return httpx.List[documents.Summary]{}, err
	}
	var out httpx.List[documents.Summary]
	err = s.searching(ctx, a, func(ctx context.Context) (err error) {
		out, err = documents.List(ctx, s.pool, a.WorkspaceID, domain.Models, f, page)
		return err
	})
	return out, err
}

func checkFilter(f documents.Filter) (documents.Filter, error) {
	fields := map[string]string{}
	if f.Competence != "" && !competencePattern.MatchString(f.Competence) {
		fields["competence"] = "Use o formato AAAA-MM."
	}
	switch f.Status {
	case "", documents.StatusIdentified, documents.StatusRetrieved, documents.StatusReviewed:
	default:
		fields["status"] = "Use identified, retrieved ou reviewed."
	}
	if f.Search = strings.TrimSpace(f.Search); len(f.Search) > 200 || !utf8.ValidString(f.Search) || strings.ContainsRune(f.Search, 0) {
		fields["q"] = "Use um texto de até 200 caracteres."
	}
	if len(fields) > 0 {
		return f, apperr.Validation(fields)
	}
	return f, nil
}

func (s *Service) searching(ctx context.Context, a Actor, search func(ctx context.Context) error) error {
	if err := s.limiter.Allow(ctx, ruleList, a.UserID.String()); err != nil {
		return err
	}
	// A busca percorre as notas do workspace: poucas de cada vez, e nenhuma sem fim.
	limited, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	leave, err := s.lists.Enter(limited, a.UserID.String())
	if err == nil {
		defer leave()
		if err = search(limited); err == nil {
			return nil
		}
	}
	if limited.Err() != nil && ctx.Err() == nil {
		err = apperr.New(apperr.KindUnprocessable, "SEARCH_TIMEOUT", "A busca demorou demais. Escolha um mês ou use um texto mais específico.")
	}
	return err
}

type Detail struct {
	documents.Detail
	LookupURL *string           `json:"lookupUrl"` // página oficial para conferência manual
	PageURL   *string           `json:"pageUrl"`   // a própria nota na SEFAZ, pelo QR Code lido ou pela chave
	Lookup    *documents.Lookup `json:"lookup"`    // nulo quando nunca houve consulta
}

func (s *Service) Get(ctx context.Context, a Actor, id identity.ID) (Detail, error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsRead); err != nil {
		return Detail{}, err
	}
	var out Detail
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) (err error) {
		out, err = detail(ctx, tx, a.WorkspaceID, id)
		return err
	})
	return out, err
}

func detail(ctx context.Context, tx pgx.Tx, ws, id identity.ID) (out Detail, err error) {
	if out.Detail, err = documents.Get(ctx, tx, ws, domain.Models, id); err != nil {
		return out, err
	}
	if out.Lookup, err = documents.GetLookup(ctx, tx, ws, id); err != nil {
		return out, err
	}
	if adapter, ok := uf.For(out.UF); ok && out.Model == domain.Model {
		page := adapter.LookupPage()
		out.LookupURL = &page
		var params string
		if out.Lookup != nil {
			params = out.Lookup.Params
		} else if out.AccessKey != nil {
			params = *out.AccessKey
		}
		if params != "" {
			direct := adapter.QRCodePage(params)
			out.PageURL = &direct
		}
	}
	return out, nil
}

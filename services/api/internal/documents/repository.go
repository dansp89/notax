package documents

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
)

// Existing é o estado necessário para decidir como tratar uma nova captura.
type Existing struct {
	ID              identity.ID
	DataSource      string
	FiscalStatus    string
	SignatureDigest *string
	// SignatureVerified: o conteúdo atual veio de um arquivo com assinatura conferida.
	SignatureVerified bool
	ManualFields      []string
}

// CreateIfAbsent cria o documento ou bloqueia e devolve o existente. A unicidade
// é garantida pelo índice em (workspace_id, access_key), inclusive sob concorrência.
func CreateIfAbsent(ctx context.Context, tx pgx.Tx, ws, user identity.ID, d Identification) (Existing, bool, error) {
	e := Existing{DataSource: d.Source, FiscalStatus: FiscalUnknown}
	err := tx.QueryRow(ctx, `
		INSERT INTO fiscal_documents (id, workspace_id, model, access_key, uf, series, number, issuer_tax_id,
			competence, issue_date, total_amount, data_source, processing_status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::text::date, $11, $12, 'identified', $13)
		ON CONFLICT (workspace_id, access_key) WHERE access_key IS NOT NULL DO NOTHING
		RETURNING id`,
		identity.New(), ws, d.Model, d.AccessKey, d.UF, d.Series, d.Number, d.IssuerTaxID,
		d.Competence, d.IssueDate, d.Total, d.Source, user).Scan(&e.ID)
	if err == nil {
		// Toda nota pertence a uma competência. Capturas são aceitas mesmo depois do
		// fechamento: o pacote entregue não muda e a novidade é sinalizada no período.
		_, err := tx.Exec(ctx, `INSERT INTO fiscal_periods (id, workspace_id, competence) VALUES ($1, $2, $3)
			ON CONFLICT (workspace_id, competence) DO NOTHING`, identity.New(), ws, d.Competence)
		return e, true, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return e, false, err
	}
	err = tx.QueryRow(ctx, `
		SELECT id, data_source, fiscal_status, signature_digest, signature_verified, manual_fields FROM fiscal_documents
		WHERE workspace_id = $1 AND access_key = $2 FOR NO KEY UPDATE`, ws, d.AccessKey).
		Scan(&e.ID, &e.DataSource, &e.FiscalStatus, &e.SignatureDigest, &e.SignatureVerified, &e.ManualFields)
	return e, false, err
}

// AddQRCodeData completa um documento conhecido só pela chave com data e valor do QR Code.
func AddQRCodeData(ctx context.Context, tx pgx.Tx, ws, id identity.ID, d Identification) error {
	_, err := tx.Exec(ctx, `
		UPDATE fiscal_documents SET issue_date = $3::text::date, total_amount = $4, data_source = 'qr_code',
		       manual_fields = manual_fields - 'issueDate' - 'totalAmount', processing_status = 'identified',
		       reviewed_at = NULL, reviewed_by = NULL, version = version + 1, updated_at = now()
		WHERE workspace_id = $1 AND id = $2 AND data_source = 'access_key'`, ws, id, d.IssueDate, d.Total)
	return err
}

// Authorize registra a autorização declarada pela fonte. A do XML prevalece sobre a da página.
func Authorize(ctx context.Context, tx pgx.Tx, ws, id identity.ID, a Authorization) error {
	_, err := tx.Exec(ctx, `
		UPDATE fiscal_documents SET fiscal_status = 'authorized', fiscal_status_source = $5,
		       authorization_protocol = $3, authorized_at = $4, version = version + 1, updated_at = now()
		WHERE workspace_id = $1 AND id = $2 AND (fiscal_status = 'unknown' OR (fiscal_status_source = 'sefaz_page' AND $5 = 'xml_protocol'))`,
		ws, id, a.Protocol, a.At, a.Source)
	return err
}

// Differs compara uma leitura com o que já foi gravado da mesma nota: valor, data e
// protocolo. O que um dos lados não informa não conta como diferença.
func Differs(ctx context.Context, tx pgx.Tx, ws, id identity.ID, d Identification, c Content) (differs bool, err error) {
	protocol := ""
	if c.Authorization != nil {
		protocol = c.Authorization.Protocol
	}
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(total_amount <> $3::numeric, false) OR COALESCE(issue_date <> $4::text::date, false)
		       OR COALESCE(regexp_replace(authorization_protocol, '\D', '', 'g') <> NULLIF(regexp_replace($5::text, '\D', '', 'g'), ''), false)
		FROM fiscal_documents WHERE workspace_id = $1 AND id = $2`, ws, id, d.Total, d.IssueDate, protocol).Scan(&differs)
	return differs, err
}

// Fill grava o conteúdo da fonte no lugar do que havia. Os dados manuais são
// substituídos, e a revisão anterior perde a validade.
func Fill(ctx context.Context, tx pgx.Tx, ws, id identity.ID, d Identification, c Content) error {
	if c.Warnings == nil {
		c.Warnings = []string{}
	}
	warnings, err := json.Marshal(c.Warnings)
	if err != nil {
		return err
	}
	b := &pgx.Batch{}
	b.Queue(`
		UPDATE fiscal_documents SET issue_date = $3::text::date, issued_at = $4, competence = $5, total_amount = $6,
		       products_amount = $7, discount_amount = $8, approx_taxes_amount = $9, change_amount = $10,
		       signature_digest = NULLIF($11::text, ''), warnings = $12, issuer_tax_id = $13,
		       data_source = $14, receipt = $15, signature_verified = $16, issue_time = $17::text::time, processing_status = 'retrieved', manual_fields = '[]',
		       reviewed_at = NULL, reviewed_by = NULL, version = version + 1, updated_at = now()
		WHERE workspace_id = $1 AND id = $2`,
		ws, id, d.IssueDate, c.IssuedAt, d.Competence, d.Total, c.Products, c.Discount, c.ApproxTaxes, c.Change,
		c.SignatureValue, warnings, d.IssuerTaxID, d.Source, c.Receipt, c.SignatureVerified, c.IssueTime)
	// O protocolo de um arquivo substituído não vale mais.
	b.Queue(`UPDATE fiscal_documents SET fiscal_status = 'unknown', fiscal_status_source = NULL, authorization_protocol = NULL, authorized_at = NULL
		WHERE workspace_id = $1 AND id = $2 AND fiscal_status_source = 'xml_protocol'`, ws, id)
	b.Queue(`DELETE FROM fiscal_parties WHERE workspace_id = $1 AND document_id = $2`, ws, id)
	b.Queue(`DELETE FROM fiscal_document_items WHERE workspace_id = $1 AND document_id = $2`, ws, id) // e seus tributos
	b.Queue(`DELETE FROM fiscal_payments WHERE workspace_id = $1 AND document_id = $2`, ws, id)
	for _, p := range c.Parties {
		b.Queue(`INSERT INTO fiscal_parties (id, workspace_id, document_id, role, name, trade_name, tax_id_type, tax_id, state_registration, city, uf)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			identity.New(), ws, id, p.Role, p.Name, p.TradeName, p.TaxIDType, p.TaxID, p.StateRegistration, p.City, p.UF)
	}
	for _, i := range c.Items {
		itemID := identity.New()
		b.Queue(`INSERT INTO fiscal_document_items (id, workspace_id, document_id, position, code, gtin, description, ncm, cest, cfop, unit,
				quantity, unit_price, gross_amount, discount_amount, approx_taxes_amount, included_in_total)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
			itemID, ws, id, i.Position, i.Code, i.GTIN, i.Description, i.NCM, i.CEST, i.CFOP, i.Unit,
			i.Quantity, i.UnitPrice, i.GrossAmount, i.DiscountAmount, i.ApproxTaxes, i.IncludedInTotal)
		for _, t := range i.Taxes {
			b.Queue(`INSERT INTO fiscal_taxes (id, workspace_id, document_id, item_id, tax, situation_code, base_amount, rate, amount, details)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				identity.New(), ws, id, itemID, t.Tax, t.SituationCode, t.BaseAmount, t.Rate, t.Amount, []byte(t.Details))
		}
	}
	for _, p := range c.Payments {
		b.Queue(`INSERT INTO fiscal_payments (id, workspace_id, document_id, position, method_code, amount) VALUES ($1, $2, $3, $4, $5, $6)`,
			identity.New(), ws, id, p.Position, p.MethodCode, p.Amount)
	}
	return tx.SendBatch(ctx, b).Close()
}

// AddFile informa se o arquivo foi registrado; falso indica conteúdo já conhecido.
func AddFile(ctx context.Context, tx pgx.Tx, ws, user, documentID identity.ID, f File) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO fiscal_files (id, workspace_id, document_id, kind, storage_key, original_name, media_type, size_bytes, sha256, created_by)
		VALUES ($1, $2, $3, 'xml', $4, $5, $6, $7, $8, $9)
		ON CONFLICT (document_id, sha256) DO NOTHING`,
		f.ID, ws, documentID, f.StorageKey, f.OriginalName, f.MediaType, f.Size, f.SHA256, user)
	return tag.RowsAffected() == 1, err
}

func RecordCapture(ctx context.Context, tx pgx.Tx, ws, user, documentID identity.ID, method, outcome string, source map[string]any) error {
	data, err := json.Marshal(source)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO fiscal_captures (id, workspace_id, document_id, method, outcome, source, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, identity.New(), ws, documentID, method, outcome, data, user)
	return err
}

const summaryColumns = `
	d.id, d.model, d.access_key, d.uf, d.series, d.number, d.issuer_tax_id, COALESCE(p.trade_name, p.name),
	d.issue_date::text, d.competence, d.total_amount::text, d.data_source, d.processing_status,
	d.fiscal_status, d.fiscal_status_source, d.signature_verified, d.warnings, d.manual_fields, d.created_at`

const fromDocuments = `
	FROM fiscal_documents d LEFT JOIN fiscal_parties p ON p.document_id = d.id AND p.role = 'issuer' `

func (s *Summary) dest() []any {
	return []any{&s.ID, &s.Model, &s.AccessKey, &s.UF, &s.Series, &s.Number, &s.IssuerTaxID, &s.IssuerName,
		&s.IssueDate, &s.Competence, &s.TotalAmount, &s.DataSource, &s.ProcessingStatus,
		&s.FiscalStatus, &s.FiscalStatusSource, &s.SignatureVerified, &s.Warnings, &s.ManualFields, &s.CreatedAt}
}

func GetSummary(ctx context.Context, q database.Querier, ws, id identity.ID) (Summary, error) {
	var s Summary
	err := q.QueryRow(ctx, `SELECT `+summaryColumns+fromDocuments+`WHERE d.workspace_id = $1 AND d.id = $2`, ws, id).Scan(s.dest()...)
	return s, err
}

// Filter restringe a listagem; campos vazios não filtram.
type Filter struct {
	Competence string `json:"competence"`
	Status     string `json:"status"`
	Search     string `json:"q"` // emitente, CNPJ/CPF, chave, número ou item
}

// matching aplica o filtro, com os parâmetros de Filter.args.
const matching = `
	WHERE d.workspace_id = $1 AND d.model = ANY($2) AND ($3::text = '' OR d.competence = $3)
	  AND ($4::text = '' OR d.processing_status = $4)
	  AND ($5::text = '' OR d.number::text = $5
	       OR ($6::text <> '' AND (strpos(d.access_key, upper($6::text)) > 0 OR strpos(d.issuer_tax_id, upper($6::text)) > 0))
	       OR strpos(unaccent(lower(concat_ws(' ', p.trade_name, p.name))), unaccent(lower($5::text))) > 0
	       OR EXISTS (SELECT 1 FROM fiscal_document_items i WHERE i.workspace_id = d.workspace_id AND i.document_id = d.id
	                  AND strpos(unaccent(lower(i.description)), unaccent(lower($5::text))) > 0)) `

func (f Filter) args(ws identity.ID, models []string, more ...any) []any {
	return append([]any{ws, models, f.Competence, f.Status, f.Search, compact(f.Search)}, more...)
}

func List(ctx context.Context, q database.Querier, ws identity.ID, models []string, f Filter, page httpx.Page) (httpx.List[Summary], error) {
	rows, err := q.Query(ctx, `SELECT `+summaryColumns+fromDocuments+matching+`
		AND ($7::text = '' OR d.id < $7::text) ORDER BY d.id DESC LIMIT $8`, f.args(ws, models, page.Cursor, page.Limit+1)...)
	if err != nil {
		return httpx.List[Summary]{}, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) {
		var s Summary
		return s, r.Scan(s.dest()...)
	})
	return httpx.NewList(items, page, func(s Summary) identity.ID { return s.ID }), err
}

// compact remove a pontuação usual de CNPJ, CPF e chave. Trechos com menos de
// cinco caracteres são ignorados: casariam com quase todas as chaves.
func compact(s string) string {
	c := strings.NewReplacer(".", "", "-", "", "/", "", " ", "").Replace(s)
	if len(c) < 5 {
		return ""
	}
	return c
}

// Get lê tudo em um único instantâneo, para nunca misturar versões do documento.
func Get(ctx context.Context, tx pgx.Tx, ws identity.ID, models []string, id identity.ID) (Detail, error) {
	found, err := Details(ctx, tx, ws, []identity.ID{id})
	if err != nil {
		return Detail{}, err
	}
	if len(found) == 0 || !slices.Contains(models, found[0].Model) {
		return Detail{}, apperr.NotFound()
	}
	return found[0], nil
}

// Details lê várias notas completas, na ordem dos identificadores, com o mesmo
// número de consultas de uma só. As que não existem ficam de fora.
func Details(ctx context.Context, tx pgx.Tx, ws identity.ID, ids []identity.ID) ([]Detail, error) {
	rows, err := tx.Query(ctx, `SELECT `+summaryColumns+`, d.issued_at, d.products_amount::text, d.discount_amount::text,
			d.approx_taxes_amount::text, d.change_amount::text, d.authorization_protocol, d.authorized_at,
			d.version, d.notes, d.reviewed_at, r.name, d.receipt`+
		fromDocuments+`LEFT JOIN users r ON r.id = d.reviewed_by
		WHERE d.workspace_id = $1 AND d.id = ANY($2::text[]) ORDER BY array_position($2::text[], d.id::text)`, ws, ids)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Detail, error) {
		d := Detail{Parties: []Party{}, Items: []Item{}, Payments: []Payment{}}
		return d, r.Scan(append(d.Summary.dest(), &d.IssuedAt, &d.ProductsAmount, &d.DiscountAmount, &d.ApproxTaxesAmount,
			&d.ChangeAmount, &d.AuthorizationProtocol, &d.AuthorizedAt,
			&d.Version, &d.Notes, &d.ReviewedAt, &d.ReviewedByName, &d.Receipt)...)
	})
	if err != nil {
		return nil, err
	}
	docs := make(map[identity.ID]*Detail, len(out))
	for i := range out {
		docs[out[i].ID] = &out[i]
	}
	type partyRow struct {
		Document identity.ID
		Party
	}
	if err := each(ctx, tx, `
		SELECT document_id, role, name, trade_name, tax_id_type, tax_id, state_registration, city, uf
		FROM fiscal_parties WHERE workspace_id = $1 AND document_id = ANY($2::text[]) ORDER BY document_id, role`, ws, ids, func(r partyRow) {
		docs[r.Document].Parties = append(docs[r.Document].Parties, r.Party)
	}); err != nil {
		return nil, err
	}
	type itemRow struct {
		Document identity.ID
		Item
	}
	if err := each(ctx, tx, `
		SELECT document_id, id, position, code, gtin, description, ncm, cest, cfop, unit, quantity::text, unit_price::text,
		       gross_amount::text, discount_amount::text, approx_taxes_amount::text, included_in_total
		FROM fiscal_document_items WHERE workspace_id = $1 AND document_id = ANY($2::text[]) ORDER BY document_id, position`, ws, ids, func(r itemRow) {
		r.Taxes = []Tax{}
		docs[r.Document].Items = append(docs[r.Document].Items, r.Item)
	}); err != nil {
		return nil, err
	}
	type paymentRow struct {
		Document identity.ID
		Payment
	}
	if err := each(ctx, tx, `
		SELECT document_id, position, method_code, amount::text
		FROM fiscal_payments WHERE workspace_id = $1 AND document_id = ANY($2::text[]) ORDER BY document_id, position`, ws, ids, func(r paymentRow) {
		docs[r.Document].Payments = append(docs[r.Document].Payments, r.Payment)
	}); err != nil {
		return nil, err
	}
	items := map[identity.ID]*Item{}
	for i := range out {
		for j := range out[i].Items {
			items[out[i].Items[j].ID] = &out[i].Items[j]
		}
	}
	if rows, err = tx.Query(ctx, `
		SELECT item_id, tax, situation_code, base_amount::text, rate::text, amount::text, details
		FROM fiscal_taxes WHERE workspace_id = $1 AND document_id = ANY($2::text[]) ORDER BY id`, ws, ids); err != nil {
		return nil, err
	}
	var itemID identity.ID
	var t Tax
	_, err = pgx.ForEachRow(rows, []any{&itemID, &t.Tax, &t.SituationCode, &t.BaseAmount, &t.Rate, &t.Amount, &t.Details}, func() error {
		items[itemID].Taxes = append(items[itemID].Taxes, t)
		t = Tax{}
		return nil
	})
	return out, err
}

func each[T any](ctx context.Context, tx pgx.Tx, sql string, ws identity.ID, ids []identity.ID, use func(T)) error {
	rows, err := tx.Query(ctx, sql, ws, ids)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	for _, r := range list {
		use(r)
	}
	return err
}

// EachByCompetence percorre as notas de um mês sem carregá-las juntas na memória.
func EachByCompetence(ctx context.Context, tx pgx.Tx, ws identity.ID, competence string, use func(Summary)) error {
	rows, err := tx.Query(ctx, `SELECT `+summaryColumns+fromDocuments+`WHERE d.workspace_id = $1 AND d.competence = $2`, ws, competence)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s Summary
		if err := rows.Scan(s.dest()...); err != nil {
			return err
		}
		use(s)
	}
	return rows.Err()
}

// OriginalFiles localiza os arquivos recebidos com as notas.
func OriginalFiles(ctx context.Context, tx pgx.Tx, ws identity.ID, ids []identity.ID) (map[identity.ID][]File, error) {
	type fileRow struct {
		Document identity.ID
		File
	}
	out := map[identity.ID][]File{}
	err := each(ctx, tx, `
		SELECT document_id, id, storage_key, original_name, media_type, size_bytes, sha256
		FROM fiscal_files WHERE workspace_id = $1 AND document_id = ANY($2::text[]) ORDER BY id`, ws, ids, func(r fileRow) {
		out[r.Document] = append(out[r.Document], r.File)
	})
	return out, err
}

// Cancel registra o cancelamento comunicado pela SEFAZ. Falso: nada mudou.
func Cancel(ctx context.Context, tx pgx.Tx, ws identity.ID, accessKey string) (id identity.ID, changed bool, err error) {
	err = tx.QueryRow(ctx, `
		UPDATE fiscal_documents SET fiscal_status = 'cancelled', fiscal_status_source = 'sefaz_event', version = version + 1, updated_at = now()
		WHERE workspace_id = $1 AND access_key = $2 AND fiscal_status <> 'cancelled' RETURNING id`, ws, accessKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, false, nil
	}
	return id, err == nil, err
}

// AddReceipt completa uma nota lida da SEFAZ antes de o texto da página ser guardado.
func AddReceipt(ctx context.Context, tx pgx.Tx, ws, id identity.ID, r *Receipt) error {
	_, err := tx.Exec(ctx, `UPDATE fiscal_documents SET receipt = $3 WHERE workspace_id = $1 AND id = $2 AND data_source = 'sefaz' AND receipt IS NULL`, ws, id, r)
	return err
}

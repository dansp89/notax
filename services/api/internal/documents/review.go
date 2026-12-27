package documents

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
)

// Changes traz somente os campos a alterar. Texto vazio apaga o valor.
type Changes struct {
	Version     int     `json:"version"`
	IssueDate   *string `json:"issueDate"`
	TotalAmount *string `json:"totalAmount"`
	IssuerName  *string `json:"issuerName"`
	Notes       *string `json:"notes"`
	Reviewed    *bool   `json:"reviewed"`
}

// Change registra o valor anterior e o novo, para o histórico.
type Change struct {
	From *string `json:"from"`
	To   *string `json:"to"`
}

type state struct {
	version                     int
	competence, source, status  string
	issueDate, total, name      *string
	notes                       *string
	manual                      []string
	reviewedBefore, dataChanged bool
}

// Apply altera um documento. Dados vindos de uma fonte fiscal nunca são editáveis:
// a pessoa só preenche o que a fonte não informou, e o campo fica marcado como manual.
func Apply(ctx context.Context, tx pgx.Tx, ws, user identity.ID, models []string, id identity.ID, c Changes) (map[string]Change, error) {
	var s state
	err := tx.QueryRow(ctx, `
		SELECT version, competence, data_source, processing_status, issue_date::text, total_amount::text, notes, manual_fields
		FROM fiscal_documents WHERE workspace_id = $1 AND id = $2 AND model = ANY($3) FOR NO KEY UPDATE`, ws, id, models).
		Scan(&s.version, &s.competence, &s.source, &s.status, &s.issueDate, &s.total, &s.notes, &s.manual)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound()
	}
	if err != nil {
		return nil, err
	}
	var closed bool
	// Regravar o período, sem mudá-lo, faz um fechamento que esteja à espera desta
	// edição falhar por conflito, em vez de usar os dados anteriores a ela.
	if err := tx.QueryRow(ctx, `UPDATE fiscal_periods SET status = status WHERE workspace_id = $1 AND competence = $2 RETURNING status = 'closed'`, ws, s.competence).Scan(&closed); err != nil {
		return nil, err
	}
	if closed {
		return nil, apperr.New(apperr.KindConflict, "PERIOD_CLOSED", "O mês desta nota está fechado. Reabra o fechamento para alterá-la.")
	}
	if c.Version != s.version {
		return nil, apperr.New(apperr.KindConflict, "VERSION_CONFLICT", "Esta nota foi alterada por outra pessoa. Recarregue antes de salvar.")
	}
	err = tx.QueryRow(ctx, `SELECT COALESCE(trade_name, name) FROM fiscal_parties WHERE workspace_id = $1 AND document_id = $2 AND role = 'issuer'`, ws, id).Scan(&s.name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	s.reviewedBefore = s.status == StatusReviewed

	fields := map[string]string{}
	date, total, name, notes := clean(c.IssueDate), clean(c.TotalAmount), clean(c.IssuerName), clean(c.Notes)
	if date != nil && *date != "" {
		if d, err := time.Parse(time.DateOnly, *date); err != nil {
			fields["issueDate"] = "Use uma data válida."
		} else if d.Format("2006-01") != s.competence {
			fields["issueDate"] = "A data precisa ser do mês indicado na chave de acesso."
		}
	}
	if total != nil && *total != "" {
		if _, err := decimal.Parse(*total, 13, 2); err != nil {
			fields["totalAmount"] = "Informe um valor com até duas casas decimais."
		} else if whole, frac, _ := strings.Cut(*total, "."); true {
			// Mesma escrita usada pelo banco, para não registrar alterações falsas.
			if whole = strings.TrimLeft(whole, "0"); whole == "" {
				whole = "0"
			}
			*total = whole + "." + (frac + "00")[:2]
		}
	}
	if name != nil && !plain(*name, 120, false) {
		fields["issuerName"] = "Use até 120 caracteres, sem quebras de linha."
	}
	if notes != nil && !plain(*notes, 1000, true) {
		fields["notes"] = "Use no máximo 1000 caracteres."
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}

	changes := map[string]Change{}
	for _, f := range []struct {
		name    string
		current **string
		next    *string
	}{{"issueDate", &s.issueDate, date}, {"totalAmount", &s.total, total}, {"issuerName", &s.name, name}} {
		if err := s.setManual(f.name, f.current, f.next, changes); err != nil {
			return nil, err
		}
	}
	if notes != nil && !same(s.notes, notes) {
		s.notes = empty(notes)
		changes["notes"] = Change{} // o texto livre não vai para o histórico
	}
	reviewed := s.reviewedBefore && !s.dataChanged // mudar dados invalida a revisão
	if c.Reviewed != nil {
		reviewed = *c.Reviewed
	}
	if reviewed != s.reviewedBefore {
		label := map[bool]string{true: "true", false: "false"}
		from, to := label[s.reviewedBefore], label[reviewed]
		changes["reviewed"] = Change{From: &from, To: &to}
	}
	if len(changes) == 0 {
		return changes, nil
	}

	status := StatusIdentified
	switch {
	case reviewed:
		status = StatusReviewed
	case s.source == SourceXML || s.source == SourceSEFAZ:
		status = StatusRetrieved
	}
	manual, err := json.Marshal(s.manual)
	if err != nil {
		return nil, err
	}
	// Uma nova confirmação só troca o revisor se a revisão estava desfeita ou os dados mudaram.
	renew := reviewed && (!s.reviewedBefore || s.dataChanged)
	if _, err := tx.Exec(ctx, `
		UPDATE fiscal_documents SET issue_date = $3::text::date, total_amount = $4::text::numeric, notes = $5, manual_fields = $6, processing_status = $7,
		       reviewed_by = CASE WHEN $8 THEN $10::text WHEN $9 THEN reviewed_by END,
		       reviewed_at = CASE WHEN $8 THEN now() WHEN $9 THEN reviewed_at END,
		       version = version + 1, updated_at = now()
		WHERE workspace_id = $1 AND id = $2`,
		ws, id, s.issueDate, s.total, s.notes, manual, status, renew, reviewed, user.String()); err != nil {
		return nil, err
	}
	if _, ok := changes["issuerName"]; ok {
		if _, err := tx.Exec(ctx, `DELETE FROM fiscal_parties WHERE workspace_id = $1 AND document_id = $2 AND role = 'issuer'`, ws, id); err != nil {
			return nil, err
		}
		if s.name != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO fiscal_parties (id, workspace_id, document_id, role, name) VALUES ($1, $2, $3, 'issuer', $4)`,
				identity.New(), ws, id, *s.name); err != nil {
				return nil, err
			}
		}
	}
	return changes, nil
}

func (s *state) setManual(name string, current **string, next *string, changes map[string]Change) error {
	if next == nil || same(*current, next) {
		return nil
	}
	if s.source == SourceXML || (*current != nil && !slices.Contains(s.manual, name)) {
		return apperr.New(apperr.KindUnprocessable, "FIELD_NOT_EDITABLE", "Dados informados pela nota não podem ser alterados.")
	}
	changes[name] = Change{From: *current, To: empty(next)}
	*current = empty(next)
	s.manual = slices.DeleteFunc(s.manual, func(f string) bool { return f == name })
	if *current != nil {
		s.manual = append(s.manual, name)
	}
	s.dataChanged = true
	return nil
}

func clean(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

func empty(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func same(a, b *string) bool {
	a, b = empty(a), empty(b)
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

func plain(s string, limit int, multiline bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && !(multiline && (r == '\n' || r == '\r' || r == '\t'))
	})
}

// HistoryEntry une as capturas às alterações feitas por pessoas.
type HistoryEntry struct {
	ID        identity.ID     `json:"id"`
	Action    string          `json:"action"`
	Method    *string         `json:"method"`
	Details   json.RawMessage `json:"details"`
	ActorName *string         `json:"actorName"`
	CreatedAt time.Time       `json:"createdAt"`
}

func History(ctx context.Context, q database.Querier, ws, id identity.ID, page httpx.Page) (httpx.List[HistoryEntry], error) {
	// document.created e document.completed já aparecem como capturas.
	rows, err := q.Query(ctx, `
		SELECT h.id, h.action, h.method, h.details, u.name, h.created_at FROM (
			SELECT id::text, 'capture.' || outcome AS action, method, source AS details, created_by::text AS actor, created_at
			FROM fiscal_captures WHERE workspace_id = $1 AND document_id = $2
			UNION ALL
			SELECT id::text, action, NULL, metadata, actor_user_id::text, created_at
			FROM audit_logs WHERE workspace_id = $1 AND entity_id = $2 AND action NOT IN ('document.created', 'document.completed')
		) h LEFT JOIN users u ON u.id = h.actor
		WHERE $3::text = '' OR h.id COLLATE "C" < $3::text COLLATE "C" ORDER BY h.id COLLATE "C" DESC LIMIT $4`, ws, id, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[HistoryEntry]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[HistoryEntry])
	return httpx.NewList(items, page, func(h HistoryEntry) identity.ID { return h.ID }), err
}

// FileInfo é o que o usuário vê de um arquivo original.
type FileInfo struct {
	ID        identity.ID `json:"id"`
	Kind      string      `json:"kind"`
	Name      string      `json:"name"`
	MediaType string      `json:"mediaType"`
	Size      int64       `json:"size"`
	SHA256    string      `json:"sha256"`
	CreatedAt time.Time   `json:"createdAt"`
}

func Exists(ctx context.Context, q database.Querier, ws identity.ID, models []string, id identity.ID) error {
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fiscal_documents WHERE workspace_id = $1 AND id = $2 AND model = ANY($3))`, ws, id, models).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperr.NotFound()
	}
	return nil
}

func Files(ctx context.Context, q database.Querier, ws, id identity.ID) ([]FileInfo, error) {
	rows, err := q.Query(ctx, `
		SELECT id, kind, original_name, media_type, size_bytes, encode(sha256, 'hex'), created_at
		FROM fiscal_files WHERE workspace_id = $1 AND document_id = $2 ORDER BY id`, ws, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[FileInfo])
}

func GetFile(ctx context.Context, q database.Querier, ws, documentID, fileID identity.ID) (File, error) {
	f := File{ID: fileID}
	err := q.QueryRow(ctx, `
		SELECT storage_key, original_name, media_type, size_bytes, sha256
		FROM fiscal_files WHERE workspace_id = $1 AND document_id = $2 AND id = $3`, ws, documentID, fileID).
		Scan(&f.StorageKey, &f.OriginalName, &f.MediaType, &f.Size, &f.SHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, apperr.NotFound()
	}
	return f, err
}

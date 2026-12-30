package documents

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

const (
	LookupPending = "pending"
	LookupDone    = "done"
	LookupFailed  = "failed"
)

// Lookup é a consulta de uma nota à página oficial.
type Lookup struct {
	Status      string     `json:"status"`
	Error       *string    `json:"error"`
	RequestedAt time.Time  `json:"requestedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
	Params      string     `json:"-"`
}

// PendingLookup é o que a tarefa precisa para consultar.
type PendingLookup struct {
	Params      string
	Attempts    int
	RequestedBy identity.ID
	AccessKey   string
	UF          string
}

// RequestLookup informa se uma nova consulta deve ser agendada. Uma consulta em
// andamento não é repetida, salvo se tiver ficado para trás. Um arquivo importado ainda é
// consultado enquanto lhe faltar a assinatura conferida ou a autorização. A chave
// sozinha não troca o conteúdo de um QR Code já lido, que é mais completo.
func RequestLookup(ctx context.Context, tx pgx.Tx, ws, user, documentID identity.ID, params string) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO fiscal_lookups (id, document_id, workspace_id, params, status, requested_by)
		SELECT $5, id, workspace_id, $3, 'pending', $4 FROM fiscal_documents
		WHERE workspace_id = $1 AND id = $2 AND (data_source IN ('access_key', 'qr_code')
		       OR (data_source = 'xml' AND (NOT signature_verified OR fiscal_status = 'unknown')))
		ON CONFLICT (document_id) DO UPDATE SET status = 'pending', attempts = 0, error = NULL,
		       requested_by = EXCLUDED.requested_by, requested_at = now(), finished_at = NULL,
		       params = CASE WHEN EXCLUDED.params LIKE '%|%' THEN EXCLUDED.params ELSE fiscal_lookups.params END
		WHERE fiscal_lookups.status <> 'pending' OR fiscal_lookups.requested_at < now() - interval '1 hour'`,
		ws, documentID, params, user, identity.New())
	return tag.RowsAffected() == 1, err
}

// RetryLookup repete a consulta com os dados do QR Code já lido ou, sem ele, com a chave.
func RetryLookup(ctx context.Context, tx pgx.Tx, ws, user, documentID identity.ID) (scheduled bool, err error) {
	var params string
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(l.params, d.access_key) FROM fiscal_documents d
		LEFT JOIN fiscal_lookups l ON l.workspace_id = d.workspace_id AND l.document_id = d.id
		WHERE d.workspace_id = $1 AND d.id = $2`, ws, documentID).Scan(&params)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return RequestLookup(ctx, tx, ws, user, documentID, params)
}

func GetLookup(ctx context.Context, q database.Querier, ws, documentID identity.ID) (*Lookup, error) {
	var l Lookup
	err := q.QueryRow(ctx, `SELECT status, error, requested_at, finished_at, params FROM fiscal_lookups WHERE workspace_id = $1 AND document_id = $2`, ws, documentID).
		Scan(&l.Status, &l.Error, &l.RequestedAt, &l.FinishedAt, &l.Params)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

// StartLookup conta a tentativa e devolve falso quando não há mais o que consultar.
func StartLookup(ctx context.Context, q database.Querier, ws, documentID identity.ID) (PendingLookup, bool, error) {
	var p PendingLookup
	err := q.QueryRow(ctx, `
		UPDATE fiscal_lookups l SET attempts = attempts + 1 FROM fiscal_documents d
		WHERE l.workspace_id = $1 AND l.document_id = $2 AND l.status = 'pending' AND d.workspace_id = l.workspace_id AND d.id = l.document_id
		RETURNING l.params, l.attempts, l.requested_by, d.access_key, d.uf`, ws, documentID).
		Scan(&p.Params, &p.Attempts, &p.RequestedBy, &p.AccessKey, &p.UF)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}

func FinishLookup(ctx context.Context, q database.Querier, ws, documentID identity.ID, status, code string) error {
	_, err := q.Exec(ctx, `
		UPDATE fiscal_lookups SET status = $3, error = NULLIF($4::text, ''), finished_at = now()
		WHERE workspace_id = $1 AND document_id = $2`, ws, documentID, status, code)
	return err
}

// Lock bloqueia uma nota existente para completá-la.
func Lock(ctx context.Context, tx pgx.Tx, ws, id identity.ID) (Existing, error) {
	e := Existing{ID: id}
	return e, tx.QueryRow(ctx, `
		SELECT data_source, fiscal_status, signature_digest, signature_verified, manual_fields FROM fiscal_documents
		WHERE workspace_id = $1 AND id = $2 FOR NO KEY UPDATE`, ws, id).Scan(&e.DataSource, &e.FiscalStatus, &e.SignatureDigest, &e.SignatureVerified, &e.ManualFields)
}

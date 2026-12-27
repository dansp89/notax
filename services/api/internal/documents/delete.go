package documents

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
)

// Deleted identifica, na auditoria, a nota que deixou de existir.
type Deleted struct {
	AccessKey   string  `json:"accessKey"`
	Number      int     `json:"number"`
	Competence  string  `json:"competence"`
	TotalAmount *string `json:"totalAmount"`
}

// Delete apaga uma nota de um mês aberto e devolve os arquivos a remover do
// storage. Os que fazem parte de um pacote entregue são mantidos.
func Delete(ctx context.Context, tx pgx.Tx, ws identity.ID, models []string, id identity.ID) (Deleted, []string, error) {
	var d Deleted
	err := tx.QueryRow(ctx, `
		SELECT access_key, number, competence, total_amount::text FROM fiscal_documents
		WHERE workspace_id = $1 AND id = $2 AND model = ANY($3) FOR UPDATE`, ws, id, models).
		Scan(&d.AccessKey, &d.Number, &d.Competence, &d.TotalAmount)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil, apperr.NotFound()
	}
	if err != nil {
		return d, nil, err
	}
	var period string
	// Como em Apply: um fechamento simultâneo falha por conflito.
	if err := tx.QueryRow(ctx, `UPDATE fiscal_periods SET status = status WHERE workspace_id = $1 AND competence = $2 RETURNING status`, ws, d.Competence).Scan(&period); err != nil {
		return d, nil, err
	}
	if err := editable(period, "apagá-la"); err != nil {
		return d, nil, err
	}
	rows, err := tx.Query(ctx, `
		DELETE FROM fiscal_files f WHERE f.workspace_id = $1 AND f.document_id = $2 AND NOT EXISTS (
			SELECT 1 FROM accounting_package_documents p WHERE p.workspace_id = f.workspace_id AND p.document_id = f.document_id)
		RETURNING f.storage_key`, ws, id)
	if err != nil {
		return d, nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return d, nil, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM fiscal_documents WHERE workspace_id = $1 AND id = $2`, ws, id)
	return d, keys, err
}

// editable recusa mudanças nas notas de um mês fechado ou em fechamento.
func editable(period, verb string) error {
	switch period {
	case "closed":
		return apperr.New(apperr.KindConflict, "PERIOD_CLOSED", "O mês desta nota está fechado. Reabra o fechamento para "+verb+".")
	case "closing":
		return apperr.New(apperr.KindConflict, "PERIOD_CLOSING", "O mês desta nota está sendo fechado. Aguarde ou cancele o fechamento para "+verb+".")
	}
	return nil
}

package documents

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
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

// Deletable separa as notas escolhidas: as de meses abertos, que podem ser apagadas,
// e quantas ficam. Com ids nulo, vale o filtro.
func Deletable(ctx context.Context, q database.Querier, ws identity.ID, models []string, f Filter, ids []identity.ID) (open []identity.ID, locked int, err error) {
	rows, err := q.Query(ctx, `SELECT d.id, COALESCE(m.status = 'open', false)`+fromDocuments+`
		LEFT JOIN fiscal_periods m ON m.workspace_id = d.workspace_id AND m.competence = d.competence`+matching+`
		AND ($7::text[] IS NULL OR d.id = ANY($7::text[])) ORDER BY d.id`, f.args(ws, models, ids)...)
	if err != nil {
		return nil, 0, err
	}
	var id identity.ID
	var free bool
	_, err = pgx.ForEachRow(rows, []any{&id, &free}, func() error {
		if free {
			open = append(open, id)
		} else {
			locked++
		}
		return nil
	})
	return open, locked, err
}

// DeleteMany apaga de uma vez as notas que ainda estão em meses abertos. Como em
// Delete, devolve os arquivos a remover do storage.
func DeleteMany(ctx context.Context, tx pgx.Tx, ws identity.ID, models []string, ids []identity.ID) (map[identity.ID]Deleted, []string, error) {
	// A mesma ordem de Delete: primeiro as notas, depois os meses.
	rows, err := tx.Query(ctx, `
		SELECT id, access_key, number, competence, total_amount::text FROM fiscal_documents
		WHERE workspace_id = $1 AND id = ANY($2::text[]) AND model = ANY($3) ORDER BY id FOR UPDATE`, ws, ids, models)
	if err != nil {
		return nil, nil, err
	}
	out, months := map[identity.ID]Deleted{}, []string{}
	var id identity.ID
	var d Deleted
	if _, err := pgx.ForEachRow(rows, []any{&id, &d.AccessKey, &d.Number, &d.Competence, &d.TotalAmount}, func() error {
		out[id] = d
		if !slices.Contains(months, d.Competence) {
			months = append(months, d.Competence)
		}
		return nil
	}); err != nil {
		return nil, nil, err
	}
	slices.Sort(months)
	open := map[string]bool{}
	for _, month := range months {
		var status string
		if err := tx.QueryRow(ctx, `UPDATE fiscal_periods SET status = status WHERE workspace_id = $1 AND competence = $2 RETURNING status`, ws, month).Scan(&status); err != nil {
			return nil, nil, err
		}
		open[month] = status == "open"
	}
	maps.DeleteFunc(out, func(_ identity.ID, d Deleted) bool { return !open[d.Competence] })
	gone := slices.Collect(maps.Keys(out))
	rows, err = tx.Query(ctx, `
		DELETE FROM fiscal_files f WHERE f.workspace_id = $1 AND f.document_id = ANY($2::text[]) AND NOT EXISTS (
			SELECT 1 FROM accounting_package_documents p WHERE p.workspace_id = f.workspace_id AND p.document_id = f.document_id)
		RETURNING f.storage_key`, ws, gone)
	if err != nil {
		return nil, nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, nil, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM fiscal_documents WHERE workspace_id = $1 AND id = ANY($2::text[])`, ws, gone)
	return out, keys, err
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

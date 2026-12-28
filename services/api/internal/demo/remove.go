package demo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"notax/api/internal/core/apperr"
	"notax/api/internal/workspace"
)

// Domain é reservado para exemplos (RFC 2606): nenhuma pessoa tem um e-mail nele.
// É também o que identifica as contas do demo.
const Domain = "demo.notax.example"

// CodeRealNotes avisa que apagar o demo levaria notas de contas reais.
const CodeRealNotes = "DEMO_HAS_REAL_NOTES"

// scope define o que é do demo: as contas do domínio e os workspaces criados por elas.
const scope = `
	CREATE TEMP TABLE demo_users ON COMMIT DROP AS SELECT id FROM users WHERE email LIKE '%@` + Domain + `';
	CREATE TEMP TABLE demo_workspaces ON COMMIT DROP AS SELECT id FROM workspaces WHERE created_by IN (SELECT id FROM demo_users)`

type Totals struct {
	Users      int `json:"users"`
	Workspaces int `json:"workspaces"`
	Notes      int `json:"notes"`
	Packages   int `json:"packages"`
	Others     int `json:"realNotes"` // notas incluídas por contas reais
}

func (d *Demo) Status(ctx context.Context) (t Totals, err error) {
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, scope); err != nil {
			return err
		}
		t, err = totals(ctx, tx)
		return err
	})
	return t, err
}

func totals(ctx context.Context, tx pgx.Tx) (t Totals, err error) {
	err = tx.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM demo_users), (SELECT count(*) FROM demo_workspaces),
		       (SELECT count(*) FROM fiscal_documents WHERE workspace_id IN (SELECT id FROM demo_workspaces)),
		       (SELECT count(*) FROM accounting_packages WHERE workspace_id IN (SELECT id FROM demo_workspaces)),
		       (SELECT count(*) FROM fiscal_documents WHERE workspace_id IN (SELECT id FROM demo_workspaces) AND created_by NOT IN (SELECT id FROM demo_users))`).
		Scan(&t.Users, &t.Workspaces, &t.Notes, &t.Packages, &t.Others)
	return t, err
}

// Remove apaga o demo inteiro ou nada. Dados reais nunca são tocados: se algum
// depender do demo, a operação para.
func (d *Demo) Remove(ctx context.Context, force bool) (t Totals, err error) {
	err = d.exclusive(ctx, func() error {
		t, err = d.remove(ctx, force)
		return err
	})
	return t, err
}

func (d *Demo) remove(ctx context.Context, force bool) (t Totals, err error) {
	var keys, workspaces []string
	err = pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, scope); err != nil {
			return err
		}
		if t, err = totals(ctx, tx); err != nil {
			return err
		}
		if t.Others > 0 && !force {
			return apperr.New(apperr.KindConflict, CodeRealNotes, fmt.Sprintf("Contas reais incluíram notas nos workspaces do demo (%d). Confirme para apagá-las também.", t.Others))
		}
		rows, err := tx.Query(ctx, `SELECT id FROM demo_workspaces`)
		if err != nil {
			return err
		}
		if workspaces, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		inUse := func(err error) error {
			if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23503" {
				return apperr.New(apperr.KindConflict, "DEMO_IN_USE", fmt.Sprintf("Uma conta do demo tem registros em um workspace real (tabela %s). Nada foi apagado.", pg.TableName))
			}
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM jobs WHERE payload->>'userId' IN (SELECT id FROM demo_users) OR payload->>'email' LIKE '%@`+Domain+`'`); err != nil {
			return err
		}
		if keys, err = workspace.Erase(ctx, tx, workspaces); err != nil {
			return inUse(err)
		}
		for _, sql := range []string{
			`DELETE FROM audit_logs WHERE workspace_id IS NULL AND (actor_user_id IN (SELECT id FROM demo_users) OR entity_id IN (SELECT id FROM demo_users))`,
			`DELETE FROM security_events WHERE user_id IN (SELECT id FROM demo_users)`,
			`DELETE FROM workspace_members WHERE user_id IN (SELECT id FROM demo_users)`,
			`DELETE FROM users WHERE id IN (SELECT id FROM demo_users)`,
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return inUse(err)
			}
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	if err := workspace.RemoveFiles(ctx, d.files, workspaces, keys); err != nil {
		return t, fmt.Errorf("o banco foi limpo, mas sobraram arquivos: %w", err)
	}
	return t, nil
}

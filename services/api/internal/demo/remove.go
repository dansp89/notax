package demo

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"notax/api/internal/core/apperr"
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
		rows, err := tx.Query(ctx, `
			SELECT storage_key FROM fiscal_files WHERE workspace_id IN (SELECT id FROM demo_workspaces)
			UNION ALL SELECT storage_key FROM accounting_packages WHERE workspace_id IN (SELECT id FROM demo_workspaces)`)
		if err != nil {
			return err
		}
		if keys, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if rows, err = tx.Query(ctx, `SELECT id FROM demo_workspaces`); err != nil {
			return err
		}
		if workspaces, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		const inDemo = ` IN (SELECT id FROM demo_workspaces)`
		for _, sql := range []string{
			`DELETE FROM jobs WHERE payload->>'workspaceId'` + inDemo + ` OR payload->>'userId' IN (SELECT id FROM demo_users)
				OR payload->>'email' LIKE '%@` + Domain + `'
				OR payload->>'shareId' IN (SELECT id FROM share_links WHERE workspace_id` + inDemo + `)
				OR payload->>'inviteId' IN (SELECT id FROM workspace_invites WHERE workspace_id` + inDemo + `)`,
			`DELETE FROM share_links WHERE workspace_id` + inDemo,
			`DELETE FROM accounting_package_documents WHERE workspace_id` + inDemo,
			`DELETE FROM accounting_packages WHERE workspace_id` + inDemo,
			`DELETE FROM fiscal_files WHERE workspace_id` + inDemo,
			`DELETE FROM fiscal_documents WHERE workspace_id` + inDemo,
			`DELETE FROM audit_logs WHERE workspace_id` + inDemo + ` OR (workspace_id IS NULL AND (actor_user_id IN (SELECT id FROM demo_users) OR entity_id IN (SELECT id FROM demo_users)))`,
			`DELETE FROM security_events WHERE user_id IN (SELECT id FROM demo_users)`,
			`DELETE FROM workspaces WHERE id` + inDemo,
			`DELETE FROM workspace_members WHERE user_id IN (SELECT id FROM demo_users)`,
			`DELETE FROM users WHERE id IN (SELECT id FROM demo_users)`,
		} {
			if _, err := tx.Exec(ctx, sql); err != nil {
				if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23503" {
					return apperr.New(apperr.KindConflict, "DEMO_IN_USE", fmt.Sprintf("Uma conta do demo tem registros em um workspace real (tabela %s). Nada foi apagado.", pg.TableName))
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	ctx = context.WithoutCancel(ctx) // o banco já foi limpo: os arquivos também precisam sair
	var failed []error
	for _, key := range keys {
		if err := d.files.Delete(ctx, key); err != nil {
			failed = append(failed, err)
		}
	}
	for _, ws := range workspaces { // só saem se estiverem vazias
		_ = d.files.Delete(ctx, ws+"/packages")
		_ = d.files.Delete(ctx, ws)
	}
	if err := errors.Join(failed...); err != nil {
		return t, fmt.Errorf("o banco foi limpo, mas sobraram arquivos: %w", err)
	}
	return t, nil
}

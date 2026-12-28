package workspace

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/storage"
)

// Delete apaga o workspace e tudo o que é dele. As contas dos membros continuam
// existindo. Só a develop pode, e precisa repetir o nome: não há como desfazer.
func (s *Service) Delete(ctx context.Context, p authentication.Principal, id identity.ID, name string) error {
	if p.User.SystemRole == nil || *p.User.SystemRole != authentication.SystemRoleDevelop {
		return apperr.New(apperr.KindForbidden, "DEVELOP_REQUIRED", "Só a conta develop apaga workspaces.")
	}
	var keys []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var current string
		err := tx.QueryRow(ctx, `SELECT name FROM workspaces WHERE id = $1 FOR UPDATE`, id).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound()
		}
		if err != nil {
			return err
		}
		if strings.TrimSpace(name) != current {
			return apperr.Validation(map[string]string{"name": "Digite o nome do workspace exatamente como ele aparece."})
		}
		// Bloqueados, os meses não começam a fechar enquanto o workspace é apagado.
		rows, err := tx.Query(ctx, `SELECT status FROM fiscal_periods WHERE workspace_id = $1 ORDER BY id FOR UPDATE`, id)
		if err != nil {
			return err
		}
		periods, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, status := range periods {
			if status == "closing" {
				return apperr.New(apperr.KindConflict, "PERIOD_CLOSING", "Um mês deste workspace está sendo fechado. Aguarde ou cancele o fechamento.")
			}
		}
		var notes, members int
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM fiscal_documents WHERE workspace_id = $1), (SELECT count(*) FROM workspace_members WHERE workspace_id = $1)`, id).Scan(&notes, &members); err != nil {
			return err
		}
		if keys, err = Erase(ctx, tx, []string{id.String()}); err != nil {
			return err
		}
		// Sem workspace: o registro precisa sobreviver a ele.
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.User.ID, Action: "workspace.deleted", EntityType: "workspace", EntityID: id,
			IP: httpx.Info(ctx).IP, Metadata: map[string]any{"notes": notes, "members": members}})
	})
	if err != nil {
		return err
	}
	if err := RemoveFiles(ctx, s.files, []string{id.String()}, keys); err != nil {
		slog.ErrorContext(ctx, "o workspace foi apagado, mas sobraram arquivos", "workspace", id, "error", err)
	}
	return nil
}

// Erase apaga do banco os workspaces e devolve os arquivos a remover depois da transação.
func Erase(ctx context.Context, tx pgx.Tx, ids []string) (keys []string, err error) {
	rows, err := tx.Query(ctx, `
		SELECT storage_key FROM fiscal_files WHERE workspace_id = ANY($1::text[])
		UNION ALL SELECT storage_key FROM accounting_packages WHERE workspace_id = ANY($1::text[])`, ids)
	if err != nil {
		return nil, err
	}
	if keys, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	for _, sql := range []string{
		`DELETE FROM jobs WHERE payload->>'workspaceId' = ANY($1::text[])
			OR payload->>'shareId' IN (SELECT id FROM share_links WHERE workspace_id = ANY($1::text[]))
			OR payload->>'inviteId' IN (SELECT id FROM workspace_invites WHERE workspace_id = ANY($1::text[]))`,
		`DELETE FROM share_links WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM accounting_package_documents WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM accounting_packages WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM fiscal_files WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM fiscal_documents WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM audit_logs WHERE workspace_id = ANY($1::text[])`,
		`DELETE FROM workspaces WHERE id = ANY($1::text[])`,
	} {
		if _, err := tx.Exec(ctx, sql, ids); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// RemoveFiles apaga os arquivos que Erase devolveu, mesmo se quem pediu desistir:
// o banco já foi limpo.
func RemoveFiles(ctx context.Context, files storage.FileStorage, ids, keys []string) error {
	ctx = context.WithoutCancel(ctx)
	var failed []error
	for _, key := range keys {
		if err := files.Delete(ctx, key); err != nil {
			failed = append(failed, err)
		}
	}
	for _, ws := range ids { // só saem se estiverem vazias
		_ = files.Delete(ctx, ws+"/packages")
		_ = files.Delete(ctx, ws)
	}
	return errors.Join(failed...)
}

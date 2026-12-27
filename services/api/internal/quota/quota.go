// Package quota limita o espaço em disco que cada conta pode ocupar.
package quota

import (
	"context"
	"fmt"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/settings"
)

// Check recusa novos arquivos de quem já passou do limite. A soma é por conta, e não
// por workspace, porque criar workspaces é livre. Quem administra a instalação não tem limite.
func Check(ctx context.Context, q database.Querier, user identity.ID) error {
	limit, err := settings.Int(ctx, q, settings.StorageAccountGB)
	if err != nil {
		return err
	}
	var full bool
	if err := q.QueryRow(ctx, `
		SELECT u.system_role IS NULL
		       AND (SELECT COALESCE(sum(size_bytes), 0) FROM fiscal_files WHERE created_by = u.id)
		         + (SELECT COALESCE(sum(size_bytes), 0) FROM accounting_packages WHERE created_by = u.id)
		         + (SELECT COALESCE(sum(octet_length(i.content)), 0) FROM workspace_images i JOIN workspaces w ON w.id = i.workspace_id WHERE w.created_by = u.id) >= $2::numeric * 1073741824
		FROM users u WHERE u.id = $1`, user, limit).Scan(&full); err != nil {
		return err
	}
	if full {
		return apperr.New(apperr.KindUnprocessable, "STORAGE_FULL", fmt.Sprintf("Os seus arquivos chegaram ao limite de %d GB desta instalação. Peça mais espaço a quem administra o NotaX.", limit))
	}
	return nil
}

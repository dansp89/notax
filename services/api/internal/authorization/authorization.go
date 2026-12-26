// Package authorization decide o acesso por workspace e permissão (RBAC).
package authorization

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

type Permission string

const (
	WorkspaceRead   Permission = "workspace.read"
	WorkspaceUpdate Permission = "workspace.update"
	MembersRead     Permission = "members.read"
	MembersManage   Permission = "members.manage"

	DocumentsRead    Permission = "documents.read"
	DocumentsCapture Permission = "documents.capture"
	DocumentsUpdate  Permission = "documents.update"

	AuditRead Permission = "audit.read"

	AccountingRead  Permission = "accounting.read"
	AccountingClose Permission = "accounting.close"
)

const RoleOwner = "owner"

// Require devolve o papel do usuário. Quem não é membro recebe "não encontrado",
// para não revelar a existência do workspace.
func Require(ctx context.Context, q database.Querier, userID, workspaceID identity.ID, perm Permission) (role string, err error) {
	var allowed bool
	err = q.QueryRow(ctx, `
		SELECT r.code, EXISTS (
			SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
			WHERE rp.role_id = r.id AND p.code = $3)
		FROM workspace_members m JOIN roles r ON r.id = m.role_id
		WHERE m.workspace_id = $1 AND m.user_id = $2`, workspaceID, userID, string(perm)).Scan(&role, &allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound()
	}
	if err != nil {
		return "", err
	}
	if !allowed {
		return role, apperr.Forbidden()
	}
	return role, nil
}

// Package audit registra operações de negócio e eventos de segurança.
package audit

import (
	"context"
	"encoding/json"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

type Entry struct {
	WorkspaceID identity.ID
	ActorID     identity.ID
	Action      string
	EntityType  string
	EntityID    identity.ID
	Metadata    map[string]any // sem segredos nem conteúdo fiscal
	IP          string
}

// Record deve usar a mesma transação da operação auditada.
func Record(ctx context.Context, q database.Querier, e Entry) error {
	if e.Metadata == nil {
		e.Metadata = map[string]any{}
	}
	meta, err := json.Marshal(e.Metadata)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO audit_logs (id, workspace_id, actor_user_id, action, entity_type, entity_id, metadata, ip)
		VALUES ($1, NULLIF($2::text, ''), NULLIF($3::text, ''), $4, $5, $6, $7, $8)`,
		identity.New(), e.WorkspaceID.String(), e.ActorID.String(), e.Action, e.EntityType, e.EntityID, meta, e.IP)
	return err
}

// SecurityEvent aceita usuário vazio quando a identidade não é conhecida.
func SecurityEvent(ctx context.Context, q database.Querier, userID identity.ID, kind, ip string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO security_events (id, user_id, kind, ip) VALUES ($1, NULLIF($2::text, ''), $3, $4)`,
		identity.New(), userID.String(), kind, ip)
	return err
}

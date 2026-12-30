// Package audit registra operações de negócio e eventos de segurança.
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
)

type Entry struct {
	WorkspaceID identity.ID
	ActorID     identity.ID
	Action      string
	EntityType  string
	EntityID    identity.ID
	Metadata    map[string]any // sem segredos nem texto livre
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

// RecordMany faz o mesmo para muitas operações de uma vez.
func RecordMany(ctx context.Context, tx pgx.Tx, entries []Entry) error {
	null := func(id identity.ID) *string {
		if id == "" {
			return nil
		}
		s := id.String()
		return &s
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"audit_logs"}, []string{"id", "workspace_id", "actor_user_id", "action", "entity_type", "entity_id", "metadata", "ip"},
		pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
			e := entries[i]
			if e.Metadata == nil {
				e.Metadata = map[string]any{}
			}
			meta, err := json.Marshal(e.Metadata)
			return []any{identity.New().String(), null(e.WorkspaceID), null(e.ActorID), e.Action, e.EntityType, e.EntityID.String(), json.RawMessage(meta), e.IP}, err
		}))
	return err
}

// SecurityEvent aceita usuário vazio quando a identidade não é conhecida.
func SecurityEvent(ctx context.Context, q database.Querier, userID identity.ID, kind, ip string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO security_events (id, user_id, kind, ip) VALUES ($1, NULLIF($2::text, ''), $3, $4)`,
		identity.New(), userID.String(), kind, ip)
	return err
}

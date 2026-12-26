package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
)

type Log struct {
	ID         identity.ID     `json:"id"`
	Action     string          `json:"action"`
	EntityType string          `json:"entityType"`
	EntityID   identity.ID     `json:"entityId"`
	ActorName  *string         `json:"actorName"`
	Metadata   json.RawMessage `json:"metadata"`
	IP         string          `json:"ip"`
	CreatedAt  time.Time       `json:"createdAt"`
}

func List(ctx context.Context, q database.Querier, ws identity.ID, page httpx.Page) (httpx.List[Log], error) {
	rows, err := q.Query(ctx, `
		SELECT a.id, a.action, a.entity_type, a.entity_id, u.name, a.metadata, a.ip, a.created_at
		FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.workspace_id = $1 AND ($2::text = '' OR a.id < $2::text) ORDER BY a.id DESC LIMIT $3`, ws, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[Log]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Log])
	return httpx.NewList(items, page, func(l Log) identity.ID { return l.ID }), err
}

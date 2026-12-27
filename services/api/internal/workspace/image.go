package workspace

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authentication"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/photo"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/quota"
)

var ruleImage = ratelimit.Rule{Name: "workspace-image", Limit: 30, Window: time.Hour}

func (s *Service) Image(ctx context.Context, p authentication.Principal, id identity.ID) (content []byte, err error) {
	if _, err := authorization.Require(ctx, s.pool, p.User.ID, id, authorization.WorkspaceRead); err != nil {
		return nil, err
	}
	err = s.pool.QueryRow(ctx, `SELECT content FROM workspace_images WHERE workspace_id = $1`, id).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound()
	}
	return content, err
}

func (s *Service) SetImage(ctx context.Context, p authentication.Principal, id identity.ID, raw []byte) (Workspace, error) {
	if _, err := authorization.Require(ctx, s.pool, p.User.ID, id, authorization.WorkspaceUpdate); err != nil {
		return Workspace{}, err
	}
	if err := s.limiter.Allow(ctx, ruleImage, p.User.ID.String()); err != nil {
		return Workspace{}, err
	}
	if err := quota.Check(ctx, s.pool, p.User.ID); err != nil {
		return Workspace{}, err
	}
	content, err := photo.Normalize(raw)
	if err != nil {
		return Workspace{}, err
	}
	return s.changeImage(ctx, p, id, "workspace.image_changed", `
		INSERT INTO workspace_images (workspace_id, id, content) VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id) DO UPDATE SET id = excluded.id, content = excluded.content, created_at = now()`, identity.New(), content)
}

func (s *Service) RemoveImage(ctx context.Context, p authentication.Principal, id identity.ID) (Workspace, error) {
	return s.changeImage(ctx, p, id, "workspace.image_removed", `DELETE FROM workspace_images WHERE workspace_id = $1`)
}

// changeImage confere a permissão na mesma transação da mudança.
func (s *Service) changeImage(ctx context.Context, p authentication.Principal, id identity.ID, action, sql string, args ...any) (Workspace, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := authorization.Require(ctx, tx, p.User.ID, id, authorization.WorkspaceUpdate); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, sql, append([]any{id}, args...)...)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{WorkspaceID: id, ActorID: p.User.ID, Action: action,
			EntityType: "workspace", EntityID: id, IP: httpx.Info(ctx).IP})
	})
	if err != nil {
		return Workspace{}, err
	}
	return s.Get(ctx, p, id)
}

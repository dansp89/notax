package application

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/modules/nfce/domain"
)

// Delete apaga a nota do NotaX. Nada é enviado à SEFAZ, e ela pode ser capturada de novo.
func (s *Service) Delete(ctx context.Context, a Actor, id identity.ID) error {
	if _, err := s.authorize(ctx, a, authorization.DocumentsUpdate); err != nil {
		return err
	}
	var keys []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		deleted, files, err := documents.Delete(ctx, tx, a.WorkspaceID, domain.Models, id)
		if err != nil {
			return err
		}
		keys = files
		return audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "document.deleted",
			EntityType: "fiscal_document", EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"document": deleted}})
	})
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err := s.files.Delete(context.WithoutCancel(ctx), key); err != nil {
			slog.WarnContext(ctx, "arquivo órfão no storage", "key", key, "error", err)
		}
	}
	return nil
}

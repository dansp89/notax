package application

import (
	"context"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/bulk"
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
	s.discard(ctx, keys)
	return nil
}

func (s *Service) discard(ctx context.Context, keys []string) {
	for _, key := range keys {
		if err := s.files.Delete(context.WithoutCancel(ctx), key); err != nil {
			slog.WarnContext(ctx, "arquivo órfão no storage", "key", key, "error", err)
		}
	}
}

// deleteBlock é quantas notas saem em cada transação.
const deleteBlock = 500

// DeleteMany apaga as notas escolhidas, em blocos. As de meses fechados ficam. Se
// algo falhar no meio, os blocos anteriores já saíram.
func (s *Service) DeleteMany(ctx context.Context, a Actor, in bulk.Selection[documents.Filter]) (out bulk.Result, err error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsUpdate); err != nil {
		return out, err
	}
	f, err := in.Check()
	if err != nil {
		return out, err
	}
	if in.Filter != nil {
		in.IDs = nil
	}
	if f, err = checkFilter(f); err != nil {
		return out, err
	}
	var ids []identity.ID
	if err := s.searching(ctx, a, func(ctx context.Context) (err error) {
		ids, out.Skipped, err = documents.Deletable(ctx, s.pool, a.WorkspaceID, domain.Models, f, in.IDs)
		return err
	}); err != nil {
		return out, err
	}
	if in.DryRun {
		out.Count = len(ids)
		return out, nil
	}
	if err := in.Confirm(len(ids)); err != nil {
		return out, err
	}
	for block := range slices.Chunk(ids, deleteBlock) {
		var keys []string
		var deleted map[identity.ID]documents.Deleted
		if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
			if deleted, keys, err = documents.DeleteMany(ctx, tx, a.WorkspaceID, domain.Models, block); err != nil {
				return err
			}
			entries := make([]audit.Entry, 0, len(deleted))
			for id, d := range deleted {
				entries = append(entries, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "document.deleted",
					EntityType: "fiscal_document", EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"document": d}})
			}
			return audit.RecordMany(ctx, tx, entries)
		}); err != nil {
			return out, err
		}
		s.discard(ctx, keys)
		out.Count += len(deleted)
		out.Skipped += len(block) - len(deleted)
	}
	return out, nil
}

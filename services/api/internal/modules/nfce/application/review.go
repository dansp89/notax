package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/modules/nfce/domain"
)

func (s *Service) Update(ctx context.Context, a Actor, id identity.ID, c documents.Changes) (Detail, error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsUpdate); err != nil {
		return Detail{}, err
	}
	var out documents.Detail
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		changes, err := documents.Apply(ctx, tx, a.WorkspaceID, a.UserID, domain.Model, id, c)
		if err != nil {
			return err
		}
		if len(changes) > 0 {
			if err := audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "document.updated",
				EntityType: "fiscal_document", EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"changes": changes}}); err != nil {
				return err
			}
		}
		out, err = documents.Get(ctx, tx, a.WorkspaceID, domain.Model, id)
		return err
	})
	return withLookup(out), err
}

func (s *Service) History(ctx context.Context, a Actor, id identity.ID, page httpx.Page) (httpx.List[documents.HistoryEntry], error) {
	if err := s.readable(ctx, a, id); err != nil {
		return httpx.List[documents.HistoryEntry]{}, err
	}
	return documents.History(ctx, s.pool, a.WorkspaceID, id, page)
}

func (s *Service) Files(ctx context.Context, a Actor, id identity.ID) ([]documents.FileInfo, error) {
	if err := s.readable(ctx, a, id); err != nil {
		return nil, err
	}
	return documents.Files(ctx, s.pool, a.WorkspaceID, id)
}

func (s *Service) readable(ctx context.Context, a Actor, id identity.ID) error {
	if _, err := s.authorize(ctx, a, authorization.DocumentsRead); err != nil {
		return err
	}
	return documents.Exists(ctx, s.pool, a.WorkspaceID, domain.Model, id)
}

// Download confere o hash antes de entregar: um arquivo corrompido ou adulterado
// no storage nunca é servido como original.
func (s *Service) Download(ctx context.Context, a Actor, id, fileID identity.ID) (documents.File, []byte, error) {
	if err := s.readable(ctx, a, id); err != nil {
		return documents.File{}, nil, err
	}
	f, err := documents.GetFile(ctx, s.pool, a.WorkspaceID, id, fileID)
	if err != nil {
		return f, nil, err
	}
	r, err := s.files.Open(ctx, f.StorageKey)
	if err != nil {
		return f, nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, MaxFileSize+1))
	if err != nil {
		return f, nil, err
	}
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], f.SHA256) {
		return f, nil, fmt.Errorf("integridade do arquivo %s violada", f.ID)
	}
	return f, data, audit.Record(ctx, s.pool, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "document.file_downloaded",
		EntityType: "fiscal_document", EntityID: id, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"fileId": f.ID}})
}

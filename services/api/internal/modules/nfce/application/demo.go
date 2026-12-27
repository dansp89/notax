package application

import (
	"context"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/documents"
	"notax/api/internal/modules/nfce/infrastructure/uf"
)

// DemoLookup é o resultado encenado da consulta. Sem página nem falha, ela fica
// em andamento; nil: nunca houve consulta.
type DemoLookup struct {
	Page    []byte
	Failure string
}

// CaptureDemo lê um QR Code como Capture, mas sem fila nem rede: nada chega à SEFAZ.
func (s *Service) CaptureDemo(ctx context.Context, a Actor, ufs []string, qr string, l *DemoLookup) (Result, error) {
	id, source, params, err := identify(CaptureInput{Type: documents.SourceQRCode, Value: qr}, ufs)
	if err != nil {
		return Result{}, err
	}
	var res Result
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if res, err = s.register(ctx, tx, a, id, source, ""); err != nil || l == nil {
			return err
		}
		_, err = documents.RequestLookup(ctx, tx, a.WorkspaceID, a.UserID, res.Document.ID, params)
		return err
	})
	if err != nil || l == nil || (l.Page == nil && l.Failure == "") {
		return res, err
	}
	p, _, err := documents.StartLookup(ctx, s.pool, a.WorkspaceID, res.Document.ID)
	if err != nil {
		return res, err
	}
	if l.Failure != "" {
		return res, s.failLookup(ctx, a.WorkspaceID, res.Document.ID, p, l.Failure)
	}
	adapter, _ := uf.For(p.UF)
	return res, s.applyPage(ctx, a.WorkspaceID, res.Document.ID, p, adapter, l.Page)
}

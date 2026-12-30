package application

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/httpx"
	"notax/api/internal/infrastructure/jobs"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/modules/nfce/infrastructure/sefaz"
	"notax/api/internal/modules/nfce/infrastructure/uf"
	"notax/api/internal/settings"
)

const (
	jobLookup         = "nfce.lookup"
	maxLookupAttempts = 8 // o mesmo da fila: cerca de 20 minutos
	// Uma chave digitada pode estar errada: a pessoa precisa saber logo que a nota não existe.
	maxKeyAttempts = 3 // cerca de 30 segundos

	lookupUnavailable = "UNAVAILABLE"
	lookupUnexpected  = "UNEXPECTED_PAGE"
	lookupMismatch    = "MISMATCH"
	lookupDisabled    = "DISABLED"
)

// PageFetcher busca uma página oficial.
type PageFetcher interface {
	Fetch(ctx context.Context, address string) ([]byte, error)
}

// ConsultationClient segue o formulário oficial, na sessão em que a imagem foi gerada.
type ConsultationClient interface {
	StartConsultation(ctx context.Context, formURL string) (sefaz.Challenge, error)
	SubmitConsultation(ctx context.Context, sessionID, accessKey, captcha string) ([][]byte, error)
}

type lookupPayload struct {
	WorkspaceID identity.ID `json:"workspaceId"`
	DocumentID  identity.ID `json:"documentId"`
}

// requestLookup agenda a consulta na mesma transação da captura, sem esperá-la.
func requestLookup(ctx context.Context, tx pgx.Tx, a Actor, docID identity.ID, params string) error {
	on, err := settings.Bool(ctx, tx, settings.SEFAZLookup)
	if err != nil || !on {
		return err
	}
	scheduled, err := documents.RequestLookup(ctx, tx, a.WorkspaceID, a.UserID, docID, params)
	if err != nil || !scheduled {
		return err
	}
	return jobs.Enqueue(ctx, tx, jobLookup, lookupPayload{a.WorkspaceID, docID})
}

// Retry consulta de novo uma nota incompleta, pelo QR Code já lido ou pela chave.
func (s *Service) Retry(ctx context.Context, a Actor, id identity.ID) (Detail, error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsCapture); err != nil {
		return Detail{}, err
	}
	if err := documents.Exists(ctx, s.pool, a.WorkspaceID, []string{domain.Model}, id); err != nil {
		return Detail{}, err
	}
	if err := s.limiter.Allow(ctx, ruleLookup, a.UserID.String()); err != nil {
		return Detail{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		on, err := settings.Bool(ctx, tx, settings.SEFAZLookup)
		if err != nil {
			return err
		}
		if !on {
			return apperr.New(apperr.KindUnprocessable, "LOOKUP_DISABLED", "A consulta à SEFAZ está desligada nesta instalação.")
		}
		scheduled, err := documents.RetryLookup(ctx, tx, a.WorkspaceID, a.UserID, id)
		if err != nil || !scheduled {
			return err
		}
		return jobs.Enqueue(ctx, tx, jobLookup, lookupPayload{a.WorkspaceID, id})
	})
	if err != nil {
		return Detail{}, err
	}
	return s.Get(ctx, a, id)
}

func (s *Service) JobHandlers() map[string]jobs.Handler {
	return map[string]jobs.Handler{jobLookup: func(ctx context.Context, raw json.RawMessage) error {
		var p lookupPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return s.lookup(ctx, p.WorkspaceID, p.DocumentID)
	}}
}

// lookup consulta fora de transação e só grava uma página que confere com a chave.
func (s *Service) lookup(ctx context.Context, ws, docID identity.ID) error {
	p, ok, err := documents.StartLookup(ctx, s.pool, ws, docID)
	if err != nil || !ok {
		return err
	}
	on, err := settings.Bool(ctx, s.pool, settings.SEFAZLookup)
	if err != nil {
		return err
	}
	if !on {
		return s.failLookup(ctx, ws, docID, p, lookupDisabled)
	}
	adapter, ok := uf.For(p.UF)
	if !ok {
		return s.failLookup(ctx, ws, docID, p, lookupUnexpected)
	}
	page, err := s.pages.Fetch(ctx, adapter.QRCodePage(p.Params))
	if err != nil {
		return s.lookupAgain(ctx, ws, docID, p, lookupUnavailable, err)
	}
	return s.applyPage(ctx, ws, docID, p, adapter, page)
}

func (s *Service) applyPage(ctx context.Context, ws, docID identity.ID, p documents.PendingLookup, adapter uf.Adapter, page []byte) error {
	id, content, err := adapter.ParsePage(page, domain.AccessKey(p.AccessKey))
	if errors.Is(err, uf.ErrPageMismatch) {
		return s.failLookup(ctx, ws, docID, p, lookupMismatch)
	}
	if err != nil {
		// Uma nota recém-emitida pode ainda não estar disponível.
		return s.lookupAgain(ctx, ws, docID, p, lookupUnexpected, err)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := documents.Lock(ctx, tx, ws, docID)
		if err != nil {
			return err
		}
		if doc.DataSource == documents.SourceXML { // o XML chegou durante a consulta
			if replace, err := prevails(ctx, tx, ws, doc, id, content); err != nil {
				return err
			} else if !replace {
				return documents.FinishLookup(ctx, tx, ws, docID, documents.LookupDone, "")
			}
		}
		if err := documents.Fill(ctx, tx, ws, docID, id, content); err != nil {
			return err
		}
		if content.Authorization != nil {
			if err := documents.Authorize(ctx, tx, ws, docID, *content.Authorization); err != nil {
				return err
			}
		}
		if err := documents.FinishLookup(ctx, tx, ws, docID, documents.LookupDone, ""); err != nil {
			return err
		}
		meta := map[string]any{"attempts": p.Attempts}
		if len(doc.ManualFields) > 0 {
			meta["replacedManualFields"] = doc.ManualFields
		}
		return recordLookup(ctx, tx, ws, docID, p, "document.lookup_completed", meta)
	})
}

// lookupAgain deixa a fila repetir mais tarde, até o limite de tentativas.
func (s *Service) lookupAgain(ctx context.Context, ws, docID identity.ID, p documents.PendingLookup, code string, cause error) error {
	limit := maxLookupAttempts
	if code == lookupUnexpected && p.Params == p.AccessKey {
		limit = maxKeyAttempts
	}
	if p.Attempts < limit {
		return cause
	}
	return s.failLookup(ctx, ws, docID, p, code)
}

func (s *Service) failLookup(ctx context.Context, ws, docID identity.ID, p documents.PendingLookup, code string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := documents.FinishLookup(ctx, tx, ws, docID, documents.LookupFailed, code); err != nil {
			return err
		}
		return recordLookup(ctx, tx, ws, docID, p, "document.lookup_failed", map[string]any{"attempts": p.Attempts, "reason": code})
	})
}

func recordLookup(ctx context.Context, tx pgx.Tx, ws, docID identity.ID, p documents.PendingLookup, action string, meta map[string]any) error {
	return audit.Record(ctx, tx, audit.Entry{WorkspaceID: ws, ActorID: p.RequestedBy, Action: action,
		EntityType: "fiscal_document", EntityID: docID, IP: httpx.Info(ctx).IP, Metadata: meta})
}

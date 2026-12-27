package application

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/modules/nfce/infrastructure/sefaz"
	"notax/api/internal/modules/nfce/infrastructure/uf"
	"notax/api/internal/settings"
)

const formUF = "13" // única UF com consulta pelo formulário

// StartSEFAZConsultation obtém a imagem com o código, que só uma pessoa responde.
func (s *Service) StartSEFAZConsultation(ctx context.Context, a Actor) (sefaz.Challenge, error) {
	ufs, client, err := s.consultation(ctx, a)
	if err != nil {
		return sefaz.Challenge{}, err
	}
	adapter, ok := uf.For(formUF)
	if !ok || !slices.Contains(ufs, formUF) {
		return sefaz.Challenge{}, apperr.New(apperr.KindUnprocessable, "UF_NOT_SUPPORTED", "Por enquanto, o NotaX atende somente notas do Amazonas.")
	}
	out, err := client.StartConsultation(ctx, adapter.LookupPage())
	if err != nil {
		return out, unavailable(ctx, err)
	}
	return out, nil
}

// SubmitSEFAZConsultation envia a chave e o código digitado, confere a nota
// devolvida e a grava com os itens.
func (s *Service) SubmitSEFAZConsultation(ctx context.Context, a Actor, sessionID, accessKey, captcha string) (Result, error) {
	ufs, client, err := s.consultation(ctx, a)
	if err != nil {
		return Result{}, err
	}
	key, err := domain.ParseAccessKey(accessKey)
	if err != nil {
		return Result{}, err
	}
	adapter, err := adapterFor(key, ufs)
	if err != nil {
		return Result{}, err
	}
	captcha = strings.TrimSpace(captcha)
	if utf8.RuneCountInString(captcha) != 4 {
		return Result{}, apperr.Validation(map[string]string{"captcha": "Informe os quatro caracteres da imagem."})
	}
	pages, err := client.SubmitConsultation(ctx, sessionID, string(key), captcha)
	if errors.Is(err, sefaz.ErrSessionExpired) {
		return Result{}, apperr.New(apperr.KindUnprocessable, "CAPTCHA_EXPIRED", "A imagem venceu. Digite o código da nova imagem.")
	}
	if err != nil {
		return Result{}, unavailable(ctx, err)
	}
	id, content, err := readPages(ctx, adapter, pages, key)
	if err != nil {
		return Result{}, err
	}
	return s.saveConsultation(ctx, a, id, content)
}

func (s *Service) consultation(ctx context.Context, a Actor) ([]string, ConsultationClient, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return nil, nil, err
	}
	on, err := settings.Bool(ctx, s.pool, settings.SEFAZLookup)
	if err != nil {
		return nil, nil, err
	}
	client, ok := s.pages.(ConsultationClient)
	if !on || !ok {
		return nil, nil, apperr.New(apperr.KindUnprocessable, "LOOKUP_DISABLED", "A consulta à SEFAZ está desligada nesta instalação.")
	}
	return ufs, client, s.limiter.Allow(ctx, ruleLookup, a.UserID.String())
}

func unavailable(ctx context.Context, err error) error {
	slog.WarnContext(ctx, "consulta pelo formulário da SEFAZ", "error", err)
	return apperr.New(apperr.KindUnprocessable, "SEFAZ_UNAVAILABLE", "O site da SEFAZ não respondeu. Tente de novo em instantes.")
}

// readPages usa a primeira página que traz a nota inteira.
func readPages(ctx context.Context, adapter uf.Adapter, pages [][]byte, key domain.AccessKey) (documents.Identification, documents.Content, error) {
	mismatch := false
	for _, page := range pages {
		id, content, err := adapter.ParsePage(page, key)
		if err == nil {
			return id, content, nil
		}
		mismatch = mismatch || errors.Is(err, uf.ErrPageMismatch)
	}
	fail := func(code, message string) (documents.Identification, documents.Content, error) {
		return documents.Identification{}, documents.Content{}, apperr.New(apperr.KindUnprocessable, code, message)
	}
	if mismatch {
		return fail("SEFAZ_MISMATCH", "A SEFAZ mostrou dados que não correspondem a esta chave, e nada foi gravado.")
	}
	for _, page := range pages {
		if message := adapter.FormError(page); message != "" {
			return fail("SEFAZ_REFUSED", "A SEFAZ respondeu: "+message)
		}
	}
	for i, page := range pages {
		slog.WarnContext(ctx, "página da SEFAZ não reconhecida", "page", i, "size", len(page), "outline", uf.Outline(page))
	}
	return fail("SEFAZ_UNEXPECTED_PAGE", "A SEFAZ respondeu, mas o NotaX não reconheceu a nota na página. Nada foi gravado.")
}

// saveConsultation troca o que veio de um XML sem assinatura conferida ou divergente, e não repete uma leitura da SEFAZ,
// o que desfaria a revisão.
func (s *Service) saveConsultation(ctx context.Context, a Actor, id documents.Identification, content documents.Content) (res Result, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, created, err := documents.CreateIfAbsent(ctx, tx, a.WorkspaceID, a.UserID, id)
		if err != nil {
			return err
		}
		outcome := documents.OutcomeDuplicate
		source := map[string]any{"origin": "sefaz_form"}
		fill := created || (doc.DataSource != documents.SourceXML && doc.DataSource != documents.SourceSEFAZ)
		if !created && doc.DataSource == documents.SourceXML {
			if fill, err = prevails(ctx, tx, a.WorkspaceID, doc, id, content); err != nil {
				return err
			}
		}
		if fill {
			if err := documents.Fill(ctx, tx, a.WorkspaceID, doc.ID, id, content); err != nil {
				return err
			}
			if content.Authorization != nil {
				if err := documents.Authorize(ctx, tx, a.WorkspaceID, doc.ID, *content.Authorization); err != nil {
					return err
				}
			}
			// Uma consulta anterior pelo QR Code não tem mais o que buscar.
			if err := documents.FinishLookup(ctx, tx, a.WorkspaceID, doc.ID, documents.LookupDone, ""); err != nil {
				return err
			}
			if len(doc.ManualFields) > 0 {
				source["replacedManualFields"] = doc.ManualFields
			}
			outcome = documents.OutcomeCompleted
			if created {
				outcome = documents.OutcomeCreated
			}
		}
		if outcome == documents.OutcomeDuplicate {
			if err := documents.AddReceipt(ctx, tx, a.WorkspaceID, doc.ID, content.Receipt); err != nil {
				return err
			}
		}
		res, err = s.finish(ctx, tx, a, doc.ID, documents.SourceAccessKey, outcome, source)
		return err
	})
	return res, err
}

// prevails diz se a página da SEFAZ substitui o arquivo já importado. Quando ele é mantido,
// a autorização vista na página é registrada, se ainda faltava.
func prevails(ctx context.Context, tx pgx.Tx, ws identity.ID, doc documents.Existing, id documents.Identification, content documents.Content) (bool, error) {
	if !doc.SignatureVerified {
		return true, nil
	}
	differs, err := documents.Differs(ctx, tx, ws, doc.ID, id, content)
	if err != nil || differs || content.Authorization == nil {
		return differs, err
	}
	return false, documents.Authorize(ctx, tx, ws, doc.ID, *content.Authorization)
}

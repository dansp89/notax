package application

import (
	"context"
	"strings"

	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/modules/nfce/infrastructure/sefaz"
	"notax/api/internal/modules/nfce/infrastructure/uf"
)

// StartSEFAZConsultation obtém o CAPTCHA oficial para uma sessão de consulta.
func (s *Service) StartSEFAZConsultation(ctx context.Context, a Actor) (sefaz.Challenge, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return sefaz.Challenge{}, err
	}
	if _, ok := uf.For("13"); !ok || !containsUF(ufs, "13") {
		return sefaz.Challenge{}, apperr.New(apperr.KindUnprocessable, "UF_NOT_SUPPORTED", "Por enquanto, o NotaX atende somente notas do Amazonas.")
	}
	client, ok := s.pages.(ConsultationClient)
	if !ok {
		return sefaz.Challenge{}, apperr.New(apperr.KindUnprocessable, "SEFAZ_FORM_UNAVAILABLE", "A consulta pelo formulário da SEFAZ não está disponível.")
	}
	if err := s.limiter.Allow(ctx, ruleLookup, a.UserID.String()); err != nil {
		return sefaz.Challenge{}, err
	}
	adapter, _ := uf.For("13")
	return client.StartConsultation(ctx, adapter.LookupPage())
}

// SubmitSEFAZConsultation envia a chave e o código CAPTCHA para o POST oficial.
func (s *Service) SubmitSEFAZConsultation(ctx context.Context, a Actor, sessionID, accessKey, captcha string) ([]byte, string, error) {
	ufs, err := s.authorize(ctx, a, authorization.DocumentsCapture)
	if err != nil {
		return nil, "", err
	}
	key, err := domain.ParseAccessKey(accessKey)
	if err != nil {
		return nil, "", err
	}
	if _, err := adapterFor(key, ufs); err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(sessionID) == "" || len(captcha) != 4 {
		return nil, "", apperr.Validation(map[string]string{
			"sessionId": "Inicie uma consulta e use a sessão retornada.",
			"captcha":   "Informe os quatro caracteres da imagem.",
		})
	}
	client, ok := s.pages.(ConsultationClient)
	if !ok {
		return nil, "", apperr.New(apperr.KindUnprocessable, "SEFAZ_FORM_UNAVAILABLE", "A consulta pelo formulário da SEFAZ não está disponível.")
	}
	if err := s.limiter.Allow(ctx, ruleLookup, a.UserID.String()); err != nil {
		return nil, "", err
	}
	return client.SubmitConsultation(ctx, sessionID, string(key), captcha)
}

func containsUF(ufs []string, target string) bool {
	for _, code := range ufs {
		if code == target {
			return true
		}
	}
	return false
}

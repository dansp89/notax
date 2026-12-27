package authentication

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/photo"
)

const gravatarURL = "https://gravatar.com/avatar/"

var gravatarClient = &http.Client{Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// UseGravatar copia a foto que a pessoa já tem no Gravatar. Só acontece quando ela
// pede: o serviço recebe apenas o hash do e-mail, e a foto passa a ser guardada aqui.
func (s *Service) UseGravatar(ctx context.Context, p Principal) (User, error) {
	if err := s.limiter.Allow(ctx, ruleAvatar, p.User.ID.String()); err != nil {
		return User{}, err
	}
	raw, err := fetchGravatar(ctx, gravatarURL, p.User.Email)
	if err != nil {
		return User{}, err
	}
	return s.SetAvatar(ctx, p, raw)
}

func fetchGravatar(ctx context.Context, base, email string) ([]byte, error) {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+hex.EncodeToString(sum[:])+"?s=512&r=g&d=404", nil)
	if err != nil {
		return nil, err
	}
	unavailable := apperr.New(apperr.KindUnprocessable, "GRAVATAR_UNAVAILABLE", "O Gravatar não respondeu. Tente de novo em instantes.")
	res, err := gravatarClient.Do(req)
	if err != nil {
		slog.WarnContext(ctx, "gravatar indisponível") // o endereço do erro traz o hash do e-mail
		return nil, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, apperr.New(apperr.KindUnprocessable, "GRAVATAR_NOT_FOUND", "Não há foto no Gravatar para o seu e-mail.")
	}
	if res.StatusCode != http.StatusOK {
		slog.WarnContext(ctx, "gravatar indisponível", "status", res.StatusCode)
		return nil, unavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, photo.MaxBytes+1))
	if len(raw) > photo.MaxBytes {
		return nil, unavailable
	}
	if err != nil {
		return nil, unavailable
	}
	return raw, nil
}

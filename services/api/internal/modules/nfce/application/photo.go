package application

import (
	"bytes"
	"context"
	"image/jpeg"
	"time"

	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/modules/nfce/domain"
	"notax/api/internal/settings"
)

const (
	MaxPhoto     = 4 << 20
	maxPhotoSide = 2600
)

var rulePhoto = ratelimit.Rule{Name: "nfce-photo", Limit: 200, Window: time.Hour, Setting: settings.LimitPhotoReads}

// PhotoReader lê a chave de uma foto fora do aparelho.
type PhotoReader interface {
	Name(ctx context.Context) (string, error)
	ReadKey(ctx context.Context, jpeg []byte) (domain.AccessKey, error)
}

// PhotoReaderName é vazio quando as fotos só são lidas no aparelho.
func (s *Service) PhotoReaderName(ctx context.Context, a Actor) (string, error) {
	if _, err := s.authorize(ctx, a, authorization.DocumentsCapture); err != nil {
		return "", err
	}
	return s.photos.Name(ctx)
}

// AuthorizePhoto roda antes de receber a foto.
func (s *Service) AuthorizePhoto(ctx context.Context, a Actor) error {
	if _, err := s.authorize(ctx, a, authorization.DocumentsCapture); err != nil {
		return err
	}
	return s.limiter.Allow(ctx, rulePhoto, a.UserID.String())
}

func (s *Service) ReadPhoto(ctx context.Context, photo []byte) (domain.AccessKey, error) {
	size, err := jpeg.DecodeConfig(bytes.NewReader(photo))
	if err != nil || len(photo) > MaxPhoto || size.Width < 1 || size.Height < 1 || size.Width > maxPhotoSide || size.Height > maxPhotoSide {
		return "", apperr.New(apperr.KindUnprocessable, "INVALID_IMAGE", "Envie uma foto JPEG de até 4 MB e 2600 pixels de lado.")
	}
	return s.photos.ReadKey(ctx, photo)
}

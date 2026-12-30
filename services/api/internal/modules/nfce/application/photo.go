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
	// ReadKey com live tenta uma vez só, para os quadros da câmera ao vivo.
	ReadKey(ctx context.Context, jpeg []byte, live bool) (domain.Reading, error)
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

// ReadPhoto só devolve um rascunho a quem pede por ele: os aplicativos antigos contam com uma chave pronta.
func (s *Service) ReadPhoto(ctx context.Context, photo []byte, live, draft bool) (domain.Reading, error) {
	size, err := jpeg.DecodeConfig(bytes.NewReader(photo))
	if err != nil || len(photo) > MaxPhoto || size.Width < 1 || size.Height < 1 || size.Width > maxPhotoSide || size.Height > maxPhotoSide {
		return domain.Reading{}, apperr.New(apperr.KindUnprocessable, "INVALID_IMAGE", "Envie uma foto JPEG de até 4 MB e 2600 pixels de lado.")
	}
	out, err := s.photos.ReadKey(ctx, photo, live)
	if err == nil && out.Key == "" && (!draft || out.Draft == "") {
		err = apperr.New(apperr.KindUnprocessable, "KEY_NOT_FOUND", "Não foi possível ler a chave. Fotografe de perto, sem reflexos e com todos os 44 números no quadro.")
	}
	return out, err
}

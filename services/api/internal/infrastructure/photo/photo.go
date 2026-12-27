// Package photo recebe e entrega as imagens pequenas de contas e workspaces.
package photo

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"

	"notax/api/internal/core/apperr"
)

const (
	MaxBytes = 2 << 20 // também é o limite das colunas no banco
	maxSide  = 1024
)

func invalid() error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_IMAGE", "Envie uma imagem JPEG ou PNG de até 2 MB e 1024 pixels de lado.")
}

// Read lê o corpo da requisição, sem passar do limite.
func Read(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBytes))
	if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
		return nil, invalid()
	}
	if err != nil {
		return nil, apperr.New(apperr.KindInvalid, "UPLOAD_INTERRUPTED", "O envio foi interrompido. Tente novamente.")
	}
	return raw, nil
}

// Normalize regrava a imagem: o que vier junto dela, como a localização da foto,
// é descartado, e só fica o que o próprio servidor gerou.
func Normalize(raw []byte) ([]byte, error) {
	size, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width < 1 || size.Height < 1 || size.Width > maxSide || size.Height > maxSide {
		return nil, invalid()
	}
	// Cada varredura de um JPEG percorre a imagem inteira, e cabem milhares em 2 MB.
	if bytes.Count(raw, []byte{0xFF, 0xDA}) > 100 && format == "jpeg" {
		return nil, invalid()
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, invalid()
	}
	var out bytes.Buffer
	if format == "png" { // mantém a transparência
		err = png.Encode(&out, img)
	} else {
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 85})
	}
	if err == nil && out.Len() > MaxBytes {
		err = invalid()
	}
	return out.Bytes(), err
}

func Write(w http.ResponseWriter, content []byte) error {
	w.Header().Set("Content-Type", http.DetectContentType(content)) // só JPEG e PNG gerados aqui
	_, err := w.Write(content)
	return err
}

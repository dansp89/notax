package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// Seal cifra com AES-256-GCM. purpose separa as chaves de cada uso, e context
// prende o resultado ao dono: copiado para outro, não abre.
func Seal(key, purpose, context string, plain []byte) ([]byte, error) {
	aead, err := newAEAD(key, purpose)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, []byte(context)), nil
}

func Open(key, purpose, context string, sealed []byte) ([]byte, error) {
	aead, err := newAEAD(key, purpose)
	if err != nil {
		return nil, err
	}
	n := aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("conteúdo cifrado inválido")
	}
	plain, err := aead.Open(nil, sealed[:n], sealed[n:], []byte(context))
	if err != nil {
		return nil, errors.New("não foi possível decifrar; o APP_SECRET mudou?")
	}
	return plain, nil
}

func newAEAD(key, purpose string) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, []byte(key), nil, purpose, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

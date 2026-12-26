// Package secret gera segredos aleatórios e os hashes guardados no banco.
package secret

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math/big"
)

// New gera um segredo de 256 bits. O banco recebe somente o hash; como a
// entropia é alta, SHA-256 é suficiente e permite busca por índice.
func New() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, Hash(token), nil
}

func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewCode gera um código uniforme de seis dígitos.
func NewCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n), nil
}

// HashCode usa HMAC: sem a chave do servidor, os códigos de seis dígitos de um
// banco vazado seriam descobertos por tentativa. O contexto impede reutilizar o hash.
func HashCode(key []byte, context, code string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("share-otp|" + context + "|" + code))
	return m.Sum(nil)
}

func Equal(a, b []byte) bool { return hmac.Equal(a, b) }

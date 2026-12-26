package authentication

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// newToken gera um segredo de 256 bits. O banco recebe somente o hash; como a
// entropia é alta, SHA-256 é suficiente e permite busca por índice.
func newToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

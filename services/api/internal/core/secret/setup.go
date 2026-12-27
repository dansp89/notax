package secret

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base32"
	"strings"
)

// SetupCode é o código pedido para criar a primeira conta. Ele vem da chave da
// instalação: não precisa ser guardado, e só quem opera o servidor consegue vê-lo.
func SetupCode(key string) (string, error) {
	b, err := hkdf.Key(sha256.New, []byte(key), nil, "notax/setup-code/v1", 10)
	if err != nil {
		return "", err
	}
	c := base32.StdEncoding.EncodeToString(b)
	return c[:4] + "-" + c[4:8] + "-" + c[8:12] + "-" + c[12:], nil
}

// IsSetupCode aceita o código em minúsculas e sem os traços.
func IsSetupCode(key, code string) (bool, error) {
	want, err := SetupCode(key)
	clean := strings.NewReplacer("-", "", " ", "")
	return err == nil && Equal([]byte(clean.Replace(want)), []byte(strings.ToUpper(clean.Replace(strings.TrimSpace(code))))), err
}

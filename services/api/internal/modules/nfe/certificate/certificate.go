// Package certificate lê e cifra o certificado digital A1 de uma empresa.
package certificate

import (
	"context"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/icpbrasil"
	"notax/api/internal/core/secret"
)

const MaxSize = 64 << 10

const sealPurpose = "notax/nfe-certificate/v1"

type Certificate struct {
	Key   *rsa.PrivateKey
	Chain [][]byte // DER; o da empresa vem primeiro
	Leaf  *x509.Certificate

	CNPJ, Holder string
}

func invalid(field, message string) error {
	return apperr.Validation(map[string]string{field: message})
}

// Parse abre um arquivo .pfx ou .p12, que precisa ter sido emitido sob roots; nulo
// significa a ICP-Brasil. A senha só é usada aqui.
func Parse(ctx context.Context, data []byte, password string, roots *x509.CertPool, now time.Time) (Certificate, error) {
	content, err := read(ctx, data, password)
	if err != nil {
		return Certificate{}, err
	}
	unreadable := invalid("file", "Não foi possível ler o arquivo. Envie o certificado A1, em .pfx ou .p12.")
	switch content.Problem {
	case "":
	case problemPassword:
		return Certificate{}, invalid("password", "A senha do certificado está incorreta.")
	case problemKeyType:
		return Certificate{}, invalid("file", "Este tipo de certificado não é aceito pela SEFAZ.")
	default:
		return Certificate{}, unreadable
	}
	var c Certificate
	if c.Key, err = x509.ParsePKCS1PrivateKey(content.Key); err != nil {
		return Certificate{}, unreadable
	}
	var certs []*x509.Certificate
	for _, raw := range content.Certs {
		x, err := x509.ParseCertificate(raw)
		if err != nil {
			return Certificate{}, unreadable
		}
		certs = append(certs, x)
	}
	// Alguns programas gravam as autoridades antes do certificado da empresa.
	for _, x := range certs {
		if pub, ok := x.PublicKey.(*rsa.PublicKey); ok && c.Leaf == nil && pub.Equal(&c.Key.PublicKey) {
			c.Leaf = x
			c.Chain = append([][]byte{x.Raw}, c.Chain...)
		} else {
			c.Chain = append(c.Chain, x.Raw)
		}
	}
	leaf := c.Leaf
	if leaf == nil {
		return c, invalid("file", "A chave do arquivo não corresponde ao certificado.")
	}
	if c.CNPJ = icpbrasil.CNPJ(leaf); c.CNPJ == "" {
		return c, invalid("file", "Este certificado não é de empresa. Use o e-CNPJ A1.")
	}
	if now.After(leaf.NotAfter) {
		return c, invalid("file", "Este certificado venceu em "+leaf.NotAfter.Format("02/01/2006")+".")
	}
	if now.Before(leaf.NotBefore) {
		return c, invalid("file", "Este certificado ainda não é válido.")
	}
	if !icpbrasil.Trusted(leaf, certs, roots, now) {
		return c, invalid("file", "Este certificado não foi emitido por uma autoridade da ICP-Brasil.")
	}
	c.Holder, _, _ = strings.Cut(leaf.Subject.CommonName, ":")
	return c, nil
}

func (c Certificate) TLS() tls.Certificate {
	return tls.Certificate{Certificate: c.Chain, PrivateKey: c.Key, Leaf: c.Leaf}
}

type stored struct {
	Key   []byte
	Chain [][]byte
}

// Seal cifra a chave e a cadeia. O contexto prende o resultado ao workspace:
// copiado para outro, não abre.
func (c Certificate) Seal(key, context string) ([]byte, error) {
	plain, err := json.Marshal(stored{x509.MarshalPKCS1PrivateKey(c.Key), c.Chain})
	if err != nil {
		return nil, err
	}
	return secret.Seal(key, sealPurpose, context, plain)
}

func Open(sealed []byte, key, context string) (c Certificate, err error) {
	plain, err := secret.Open(key, sealPurpose, context, sealed)
	if err != nil {
		return c, err
	}
	var s stored
	if err := json.Unmarshal(plain, &s); err != nil || len(s.Chain) == 0 {
		return c, errors.New("certificado cifrado inválido")
	}
	if c.Key, err = x509.ParsePKCS1PrivateKey(s.Key); err != nil {
		return c, errors.New("certificado cifrado inválido")
	}
	if c.Leaf, err = x509.ParseCertificate(s.Chain[0]); err != nil {
		return c, errors.New("certificado cifrado inválido")
	}
	c.Chain, c.CNPJ = s.Chain, icpbrasil.CNPJ(c.Leaf)
	return c, nil
}

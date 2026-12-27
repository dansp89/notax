// Package certificate lê e cifra o certificado digital A1 de uma empresa.
package certificate

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"notax/api/internal/core/apperr"
)

const MaxSize = 64 << 10

type Certificate struct {
	Key   *rsa.PrivateKey
	Chain [][]byte // DER; o da empresa vem primeiro
	Leaf  *x509.Certificate

	CNPJ, Holder string
}

func invalid(field, message string) error {
	return apperr.Validation(map[string]string{field: message})
}

// Parse abre um arquivo .pfx ou .p12. A senha só é usada aqui.
func Parse(data []byte, password string, now time.Time) (Certificate, error) {
	key, leaf, cas, err := pkcs12.DecodeChain(data, password)
	if errors.Is(err, pkcs12.ErrIncorrectPassword) {
		return Certificate{}, invalid("password", "A senha do certificado está incorreta.")
	}
	if err != nil {
		return Certificate{}, invalid("file", "Não foi possível ler o arquivo. Envie o certificado A1, em .pfx ou .p12.")
	}
	var c Certificate
	var ok bool
	if c.Key, ok = key.(*rsa.PrivateKey); !ok {
		return c, invalid("file", "Este tipo de certificado não é aceito pela SEFAZ.")
	}
	// Alguns programas gravam as autoridades antes do certificado da empresa.
	for _, x := range append([]*x509.Certificate{leaf}, cas...) {
		if pub, ok := x.PublicKey.(*rsa.PublicKey); ok && c.Leaf == nil && pub.Equal(&c.Key.PublicKey) {
			c.Leaf = x
			c.Chain = append([][]byte{x.Raw}, c.Chain...)
		} else {
			c.Chain = append(c.Chain, x.Raw)
		}
	}
	if leaf = c.Leaf; leaf == nil {
		return c, invalid("file", "A chave do arquivo não corresponde ao certificado.")
	}
	if c.CNPJ = cnpj(leaf); c.CNPJ == "" {
		return c, invalid("file", "Este certificado não é de empresa. Use o e-CNPJ A1.")
	}
	if now.After(leaf.NotAfter) {
		return c, invalid("file", "Este certificado venceu em "+leaf.NotAfter.Format("02/01/2006")+".")
	}
	if now.Before(leaf.NotBefore) {
		return c, invalid("file", "Este certificado ainda não é válido.")
	}
	c.Holder, _, _ = strings.Cut(leaf.Subject.CommonName, ":")
	return c, nil
}

var (
	oidAltName  = asn1.ObjectIdentifier{2, 5, 29, 17}
	oidCNPJ     = asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3} // ICP-Brasil
	cnpjPattern = regexp.MustCompile(`^[A-Z0-9]{12}[0-9]{2}$`)
)

func cnpj(c *x509.Certificate) string {
	for _, e := range c.Extensions {
		if !e.Id.Equal(oidAltName) {
			continue
		}
		var names []asn1.RawValue
		if _, err := asn1.Unmarshal(e.Value, &names); err != nil {
			continue
		}
		for _, n := range names {
			var id asn1.ObjectIdentifier
			if n.Class != asn1.ClassContextSpecific || n.Tag != 0 {
				continue
			}
			rest, err := asn1.Unmarshal(n.Bytes, &id)
			if err != nil || !id.Equal(oidCNPJ) {
				continue
			}
			var explicit, value asn1.RawValue
			if _, err := asn1.Unmarshal(rest, &explicit); err != nil {
				continue
			}
			if _, err := asn1.Unmarshal(explicit.Bytes, &value); err == nil && cnpjPattern.Match(value.Bytes) {
				return string(value.Bytes)
			}
		}
	}
	// Nos e-CNPJ, o nome é "RAZÃO SOCIAL:CNPJ". O e-CPF tem 11 dígitos e não casa.
	cn := c.Subject.CommonName
	if s := cn[strings.LastIndex(cn, ":")+1:]; s != cn && cnpjPattern.MatchString(s) {
		return s
	}
	return ""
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
func (c Certificate) Seal(secret, context string) ([]byte, error) {
	plain, err := json.Marshal(stored{x509.MarshalPKCS1PrivateKey(c.Key), c.Chain})
	if err != nil {
		return nil, err
	}
	aead, err := newAEAD(secret)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, []byte(context)), nil
}

func Open(sealed []byte, secret, context string) (c Certificate, err error) {
	aead, err := newAEAD(secret)
	if err != nil {
		return c, err
	}
	if len(sealed) < aead.NonceSize() {
		return c, errors.New("certificado cifrado inválido")
	}
	n := aead.NonceSize()
	plain, err := aead.Open(nil, sealed[:n], sealed[n:], []byte(context))
	if err != nil {
		return c, errors.New("não foi possível decifrar o certificado; o APP_SECRET mudou?")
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
	c.Chain, c.CNPJ = s.Chain, cnpj(c.Leaf)
	return c, nil
}

func newAEAD(secret string) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "notax/nfe-certificate/v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Package icpbrasil confere certificados emitidos sob a ICP-Brasil.
package icpbrasil

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	_ "embed"
	"encoding/asn1"
	"encoding/pem"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Autoridades da ICP-Brasil com chave RSA, publicadas pelo ITI em 2026-12:
// https://acraiz.icpbrasil.gov.br/credenciadas/CertificadosAC-ICP-Brasil/ACcompactado.zip
// As intermediárias entram porque nem todo arquivo A1 traz a cadeia inteira.
//
//go:embed icp-brasil.pem
var icpBrasil []byte

type pools struct{ roots, intermediates *x509.CertPool }

var official = sync.OnceValue(func() pools {
	p := pools{x509.NewCertPool(), x509.NewCertPool()}
	for rest := icpBrasil; ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return p
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			panic("icp-brasil.pem inválido: " + err.Error())
		}
		if bytes.Equal(c.RawIssuer, c.RawSubject) {
			p.roots.AddCert(c)
		} else {
			p.intermediates.AddCert(c)
		}
	}
})

// MaxKeyBits limita as chaves aceitas: uma muito maior prende o processador na conferência.
const MaxKeyBits = 8192

// Trusted confere se o certificado foi emitido sob roots; nulo significa a
// ICP-Brasil. Sem isso, qualquer pessoa criaria um certificado com o CNPJ de outra.
func Trusted(leaf *x509.Certificate, chain []*x509.Certificate, roots *x509.CertPool, now time.Time) bool {
	intermediates := x509.NewCertPool()
	if roots == nil {
		p := official()
		roots, intermediates = p.roots, p.intermediates.Clone()
	}
	for _, c := range append([]*x509.Certificate{leaf}, chain...) {
		if pub, ok := c.PublicKey.(*rsa.PublicKey); ok && pub.N.BitLen() > MaxKeyBits {
			return false
		}
	}
	for _, c := range chain {
		intermediates.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	return err == nil
}

var (
	oidAltName  = asn1.ObjectIdentifier{2, 5, 29, 17}
	oidCNPJ     = asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3} // ICP-Brasil
	cnpjPattern = regexp.MustCompile(`^[A-Z0-9]{12}[0-9]{2}$`)
)

// CNPJ devolve o da empresa titular, ou "" quando o certificado não é de empresa.
func CNPJ(c *x509.Certificate) string {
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

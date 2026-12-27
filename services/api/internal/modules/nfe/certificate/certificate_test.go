package certificate

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"math/big"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"notax/api/internal/core/apperr"
)

func issue(t *testing.T, name string) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return key, c
}

func TestParseFormatsAndOrder(t *testing.T) {
	key, leaf := issue(t, "EMPRESA FICTICIA:99888777000166")
	_, ca := issue(t, "AC FICTICIA")
	for name, enc := range map[string]*pkcs12.Encoder{"RC2, usado pelo Windows": pkcs12.LegacyRC2, "3DES": pkcs12.LegacyDES, "AES": pkcs12.Modern2023} {
		for _, order := range [][]*x509.Certificate{{leaf, ca}, {ca, leaf}} {
			data, err := enc.Encode(key, order[0], order[1:], "senha")
			if err != nil {
				t.Fatal(err)
			}
			roots := x509.NewCertPool()
			roots.AddCert(leaf)
			c, err := Parse(t.Context(), data, "senha", roots, time.Now())
			if err != nil || c.CNPJ != "99888777000166" || c.Holder != "EMPRESA FICTICIA" || !bytes.Equal(c.Chain[0], leaf.Raw) || len(c.Chain) != 2 {
				t.Errorf("%s: %v %+v", name, err, c.CNPJ)
			}
		}
	}
}

// A senha seria processada 2^62 vezes, o que levaria milhares de anos.
func TestParseGivesUpOnEndlessFile(t *testing.T) {
	t.Parallel()
	type algorithm struct{ ID asn1.ObjectIdentifier }
	type digest struct {
		Algorithm algorithm
		Digest    []byte
	}
	type mac struct {
		Digest     digest
		Salt       []byte
		Iterations int
	}
	type content struct {
		Type asn1.ObjectIdentifier
		Data []byte `asn1:"tag:0,explicit"`
	}
	file, err := asn1.Marshal(struct {
		Version int
		Safe    content
		Mac     mac
	}{3, content{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}, []byte{0x30, 0}},
		mac{digest{algorithm{asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}}, make([]byte, 20)}, []byte("sal"), 1 << 62}})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = Parse(t.Context(), file, "senha", nil, start)
	var e *apperr.Error
	if took := time.Since(start); !errors.As(err, &e) || e.Fields["file"] == "" || took < readerTimeout/2 || took > readerTimeout+20*time.Second {
		t.Errorf("%v em %s", err, took)
	}
	if len(readers) != 0 {
		t.Error("vaga não devolvida")
	}
}

func TestOnlyICPBrasilByDefault(t *testing.T) {
	key, leaf := issue(t, "EMPRESA FICTICIA:99888777000166")
	data, err := pkcs12.Modern.Encode(key, leaf, nil, "senha")
	if err != nil {
		t.Fatal(err)
	}
	var e *apperr.Error
	if _, err := Parse(t.Context(), data, "senha", nil, time.Now()); !errors.As(err, &e) || e.Fields["file"] == "" {
		t.Errorf("aceitou um certificado autoassinado: %v", err)
	}
}

func TestSealIsBoundToWorkspaceAndSecret(t *testing.T) {
	key, leaf := issue(t, "EMPRESA FICTICIA:99888777000166")
	sealed, err := Certificate{Key: key, Leaf: leaf, Chain: [][]byte{leaf.Raw}}.Seal("segredo", "ws1")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := Open(sealed, "segredo", "ws1"); err != nil || !c.Key.Equal(key) || c.CNPJ != "99888777000166" {
		t.Error(err)
	}
	for _, x := range [][2]string{{"segredo", "ws2"}, {"outro", "ws1"}} {
		if _, err := Open(sealed, x[0], x[1]); err == nil {
			t.Error("abriu com contexto errado")
		}
	}
}

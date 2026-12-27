package certificate

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"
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
			c, err := Parse(data, "senha", time.Now())
			if err != nil || c.CNPJ != "99888777000166" || c.Holder != "EMPRESA FICTICIA" || !bytes.Equal(c.Chain[0], leaf.Raw) || len(c.Chain) != 2 {
				t.Errorf("%s: %v %+v", name, err, c.CNPJ)
			}
		}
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

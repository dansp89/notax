package sefaz

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/xml"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"notax/api/internal/modules/nfe/certificate"
)

func TestEventRequestIsSigned(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "FICTICIA:99888777000166"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	k := "13261211222333000181550010000001" + "001123456789"
	out, err := EventRequest(certificate.Certificate{Key: key, Leaf: leaf, CNPJ: "99888777000166"}, []string{k}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("NOTAX_SIGNED_EVENT"); path != "" { // conferência externa com xmlsec1
		_, event, _ := strings.Cut(out, "</idLote>")
		if err := os.WriteFile(path, []byte(strings.TrimSuffix(event, "</envEvento>")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var x struct {
		ID     string `xml:"evento>infEvento>chNFe"`
		Digest string `xml:"evento>Signature>SignedInfo>Reference>DigestValue"`
		Value  string `xml:"evento>Signature>SignatureValue"`
	}
	if err := xml.Unmarshal([]byte(out), &x); err != nil || x.ID != k {
		t.Fatal(err, x.ID)
	}
	between := func(a, b string) string { return a + strings.SplitN(strings.SplitN(out, a, 2)[1], b, 2)[0] + b }
	inf := strings.Replace(between("<infEvento", "</infEvento>"), "<infEvento", `<infEvento xmlns="`+namespace+`"`, 1)
	if d := sha1.Sum([]byte(inf)); base64.StdEncoding.EncodeToString(d[:]) != x.Digest {
		t.Error("resumo não confere")
	}
	info := strings.Replace(between("<SignedInfo>", "</SignedInfo>"), "<SignedInfo>", `<SignedInfo xmlns="http://www.w3.org/2000/09/xmldsig#">`, 1)
	sum := sha1.Sum([]byte(info))
	sig, _ := base64.StdEncoding.DecodeString(x.Value)
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA1, sum[:], sig); err != nil {
		t.Error(err)
	}
	if _, err := EventRequest(certificate.Certificate{Key: key, Leaf: leaf}, []string{"<x>"}, time.Now()); err == nil {
		t.Error("aceitou chave inválida")
	}
}

func TestClientTrustsBothServices(t *testing.T) {
	if _, err := NewClient(); err != nil {
		t.Fatal(err)
	}
}

func TestParseEvents(t *testing.T) {
	r, err := ParseEvents([]byte(`<E><B><retEnvEvento><cStat>128</cStat><retEvento><infEvento><cStat>573</cStat><chNFe>a</chNFe></infEvento></retEvento><retEvento><infEvento><cStat>596</cStat><xMotivo>Fora do prazo</xMotivo><chNFe>b</chNFe></infEvento></retEvento></retEnvEvento></B></E>`))
	if err != nil || !r["a"].OK || r["b"].OK || r["b"].Reason != "596 Fora do prazo" {
		t.Error(r, err)
	}
	if _, err := ParseEvents([]byte(`<retEnvEvento><cStat>215</cStat></retEnvEvento>`)); err == nil {
		t.Error("aceitou lote recusado")
	}
}

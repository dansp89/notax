package domain

import (
	"crypto/x509"
	"os"
	"strings"
	"testing"
	"time"
)

// A nota fictícia foi assinada com o xmlsec1, para que a forma canônica seja conferida
// contra outra implementação.
func TestSignedByIssuer(t *testing.T) {
	data, err := os.ReadFile("testdata/nota-assinada.xml")
	if err != nil {
		t.Fatal(err)
	}
	ca, err := os.ReadFile("testdata/autoridade.pem")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca)
	const issuer = "11222333000181"
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	valid := string(data)
	bare := valid[strings.Index(valid, "<NFe"):]
	wrapped := `<nfeProc xmlns="http://www.portalfiscal.inf.br/nfe" xmlns:y="urn:y" versao="4.00">` + bare + `<protNFe><infProt/></protNFe></nfeProc>`
	for name, x := range map[string]string{"nota": valid, "com protocolo": wrapped, "quebras do Windows": strings.ReplaceAll(valid, "\n", "\r\n")} {
		if !SignedByIssuer([]byte(x), issuer, at, roots) {
			t.Errorf("%s: assinatura válida recusada", name)
		}
	}
	if !SignedByIssuer(data, "11222333000262", at, roots) {
		t.Error("filial recusada")
	}
	if SignedByIssuer(data, "99888777000166", at, roots) || SignedByIssuer(data, "", at, roots) {
		t.Error("aceitou a assinatura de outra empresa")
	}
	if SignedByIssuer(data, issuer, at, nil) {
		t.Error("aceitou um certificado de fora da ICP-Brasil")
	}
	if SignedByIssuer(data, issuer, at.AddDate(-30, 0, 0), roots) {
		t.Error("aceitou um certificado fora da validade")
	}
	inf := bare[strings.Index(bare, "<infNFe"):strings.Index(bare, "<Signature")]
	fake := strings.Replace(inf, "<vNF>3.33", "<vNF>9.99", 1)
	for name, x := range map[string]string{
		"valor alterado":     strings.Replace(bare, "<vNF>3.33", "<vNF>9.99", 1),
		"atributo alterado":  strings.Replace(bare, `nItem="1"`, `nItem="2"`, 1),
		"espaço removido":    strings.Replace(bare, "\n  <emit>", "<emit>", 1),
		"resumo alterado":    strings.Replace(bare, "<DigestValue>", "<DigestValue>AA", 1),
		"duas notas":         strings.Replace(bare, inf, inf+fake, 1),
		"nota falsa antes":   strings.Replace(bare, inf, fake+inf, 1),
		"nota embrulhada":    strings.Replace(bare, inf, fake+"<outro>"+inf+"</outro>", 1),
		"atributo repetido":  strings.Replace(bare, `nItem="1"`, `nItem="1" nItem="1"`, 1),
		"outra referência":   strings.Replace(bare, `URI="#`, `URI="#x`, 1),
		"sem a assinatura":   bare[:strings.Index(bare, "<Signature")] + "</NFe>",
		"outro algoritmo":    strings.Replace(bare, "#rsa-sha1", "#hmac-sha1", 1),
		"assinatura trocada": strings.Replace(bare, "<SignatureValue>", "<SignatureValue>AAAA", 1),
	} {
		if x == bare {
			t.Fatalf("%s: o teste não alterou a nota", name)
		}
		if SignedByIssuer([]byte(x), issuer, at, roots) {
			t.Errorf("%s: aceita", name)
		}
	}
}

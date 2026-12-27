package sefaz

import (
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"notax/api/internal/core/decimal"
	"notax/api/internal/modules/nfe/certificate"
)

const (
	namespace   = "http://www.portalfiscal.inf.br/nfe"
	maxDocument = 4 << 20

	StatusEmpty   = "137"
	StatusFound   = "138"
	StatusBlocked = "656"

	eventAcknowledge = "210210"
	MaxEvents        = 20
)

func distributionRequest(cnpj, uf string, nsu int64) string {
	return fmt.Sprintf(`<distDFeInt xmlns="%s" versao="1.01"><tpAmb>1</tpAmb><cUFAutor>%s</cUFAutor><CNPJ>%s</CNPJ><distNSU><ultNSU>%015d</ultNSU></distNSU></distDFeInt>`, namespace, uf, cnpj, nsu)
}

type Batch struct {
	Status  string `xml:"cStat"`
	Reason  string `xml:"xMotivo"`
	LastNSU int64  `xml:"ultNSU"`
	MaxNSU  int64  `xml:"maxNSU"`
	Zips    []struct {
		Schema string `xml:"schema,attr"`
		Data   string `xml:",chardata"`
	} `xml:"loteDistDFeInt>docZip"`
}

func ParseBatch(data []byte) (b Batch, err error) {
	if err = decode(data, "retDistDFeInt", &b); err == nil && b.Status == "" {
		err = errors.New("resposta da SEFAZ sem situação")
	}
	return b, err
}

// Document é um item do lote; só um dos campos é preenchido. Os três vazios
// indicam um tipo que não interessa ao NotaX.
type Document struct {
	XML          []byte // nota completa
	Summary      *Summary
	CancelledKey string
}

type Summary struct {
	Key         string
	IssuerTaxID string
	IssuerName  string
	IssueDate   string
	Total       decimal.Decimal
	Cancelled   bool
}

var keyPattern = regexp.MustCompile(`^[0-9]{6}[A-Z0-9]{12}[0-9]{26}$`)

func (b Batch) Document(i int) (d Document, err error) {
	z := b.Zips[i]
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(z.Data), ""))
	if err != nil {
		return d, err
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return d, err
	}
	data, err := io.ReadAll(io.LimitReader(r, maxDocument+1))
	if err != nil {
		return d, err
	}
	if len(data) > maxDocument {
		return d, errors.New("documento grande demais")
	}
	kind, _, _ := strings.Cut(z.Schema, "_")
	switch kind {
	case "procNFe":
		d.XML = data
	case "resNFe":
		d.Summary, err = parseSummary(data)
	case "resEvento":
		var e struct {
			Key  string `xml:"chNFe"`
			Type string `xml:"tpEvento"`
		}
		err = xml.Unmarshal(data, &e)
		d.CancelledKey = cancelled(e.Type, e.Key, "135")
	case "procEventoNFe":
		var e struct {
			Key    string `xml:"evento>infEvento>chNFe"`
			Type   string `xml:"evento>infEvento>tpEvento"`
			Status string `xml:"retEvento>infEvento>cStat"`
		}
		err = xml.Unmarshal(data, &e)
		d.CancelledKey = cancelled(e.Type, e.Key, e.Status)
	}
	return d, err
}

// 135, 136 e 155: evento registrado, sem vínculo e fora do prazo.
func cancelled(kind, key, status string) string {
	if kind == "110111" && keyPattern.MatchString(key) && (status == "135" || status == "136" || status == "155") {
		return key
	}
	return ""
}

func parseSummary(data []byte) (*Summary, error) {
	var x struct {
		Key      string `xml:"chNFe"`
		CNPJ     string `xml:"CNPJ"`
		CPF      string `xml:"CPF"`
		Name     string `xml:"xNome"`
		IssuedAt string `xml:"dhEmi"`
		Total    string `xml:"vNF"`
		Status   string `xml:"cSitNFe"`
	}
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, err
	}
	at, err := time.Parse(time.RFC3339, x.IssuedAt)
	if err != nil {
		return nil, err
	}
	total, err := decimal.Parse(x.Total, 13, 2)
	if err != nil {
		return nil, err
	}
	if !keyPattern.MatchString(x.Key) {
		return nil, errors.New("resumo sem chave válida")
	}
	return &Summary{x.Key, x.CNPJ + x.CPF, x.Name, at.Format(time.DateOnly), total, x.Status != "1"}, nil
}

var brasilia = time.FixedZone("BRT", -3*60*60)

// EventRequest monta e assina o lote. Os trechos assinados já são escritos na
// forma canônica (C14N): namespace antes dos atributos, sem espaços nem
// elementos abreviados.
func EventRequest(cert certificate.Certificate, keys []string, now time.Time) (string, error) {
	if len(keys) == 0 || len(keys) > MaxEvents {
		return "", errors.New("quantidade de eventos inválida")
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<envEvento xmlns="%s" versao="1.00"><idLote>%d</idLote>`, namespace, now.UnixMilli())
	for _, key := range keys {
		if !keyPattern.MatchString(key) {
			return "", errors.New("chave inválida")
		}
		id := "ID" + eventAcknowledge + key + "01"
		content := `<cOrgao>91</cOrgao><tpAmb>1</tpAmb><CNPJ>` + cert.CNPJ + `</CNPJ><chNFe>` + key + `</chNFe><dhEvento>` +
			now.In(brasilia).Format("2006-01-02T15:04:05-07:00") + `</dhEvento><tpEvento>` + eventAcknowledge +
			`</tpEvento><nSeqEvento>1</nSeqEvento><verEvento>1.00</verEvento><detEvento versao="1.00"><descEvento>Ciencia da Operacao</descEvento></detEvento></infEvento>`
		digest := sha1.Sum([]byte(`<infEvento xmlns="` + namespace + `" Id="` + id + `">` + content))
		const dsig = "http://www.w3.org/2000/09/xmldsig#"
		info := `<CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"></CanonicalizationMethod><SignatureMethod Algorithm="` + dsig + `rsa-sha1"></SignatureMethod>` +
			`<Reference URI="#` + id + `"><Transforms><Transform Algorithm="` + dsig + `enveloped-signature"></Transform><Transform Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"></Transform></Transforms>` +
			`<DigestMethod Algorithm="` + dsig + `sha1"></DigestMethod><DigestValue>` + base64.StdEncoding.EncodeToString(digest[:]) + `</DigestValue></Reference></SignedInfo>`
		sum := sha1.Sum([]byte(`<SignedInfo xmlns="` + dsig + `">` + info))
		signature, err := rsa.SignPKCS1v15(rand.Reader, cert.Key, crypto.SHA1, sum[:]) // algoritmo exigido pelo leiaute
		if err != nil {
			return "", err
		}
		b.WriteString(`<evento xmlns="` + namespace + `" versao="1.00"><infEvento Id="` + id + `">` + content +
			`<Signature xmlns="` + dsig + `"><SignedInfo>` + info + `<SignatureValue>` + base64.StdEncoding.EncodeToString(signature) +
			`</SignatureValue><KeyInfo><X509Data><X509Certificate>` + base64.StdEncoding.EncodeToString(cert.Leaf.Raw) + `</X509Certificate></X509Data></KeyInfo></Signature></evento>`)
	}
	b.WriteString(`</envEvento>`)
	return b.String(), nil
}

type EventResult struct {
	OK     bool
	Reason string
}

func ParseEvents(data []byte) (map[string]EventResult, error) {
	var x struct {
		Status string `xml:"cStat"`
		Reason string `xml:"xMotivo"`
		Events []struct {
			Key    string `xml:"infEvento>chNFe"`
			Status string `xml:"infEvento>cStat"`
			Reason string `xml:"infEvento>xMotivo"`
		} `xml:"retEvento"`
	}
	if err := decode(data, "retEnvEvento", &x); err != nil {
		return nil, err
	}
	if x.Status != "128" { // 128: lote processado
		return nil, fmt.Errorf("lote de eventos recusado: %s %s", x.Status, x.Reason)
	}
	out := map[string]EventResult{}
	for _, e := range x.Events {
		// 573: a ciência já havia sido registrada, por outro sistema.
		out[e.Key] = EventResult{e.Status == "135" || e.Status == "136" || e.Status == "573", e.Status + " " + e.Reason}
	}
	return out, nil
}

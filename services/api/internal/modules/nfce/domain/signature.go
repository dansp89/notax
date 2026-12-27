package domain

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"notax/api/internal/core/icpbrasil"
)

const (
	dsig = "http://www.w3.org/2000/09/xmldsig#"
	c14n = "http://www.w3.org/TR/2001/REC-xml-c14n-20010315"
)

// SignedByIssuer confere se a nota foi assinada pela empresa que a emitiu, com um
// certificado válido na data da emissão. Só reconhece a forma exata do leiaute da NF-e:
// o que for diferente fica sem conferência. roots nulo significa a ICP-Brasil.
func SignedByIssuer(data []byte, issuerTaxID string, issuedAt time.Time, roots *x509.CertPool) bool {
	s, err := readSignature(data)
	if err != nil {
		return false
	}
	der, err := s.bytes("KeyInfo/X509Data/X509Certificate")
	if err != nil {
		return false
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return false
	}
	// Uma filial pode assinar com o certificado da matriz: os 8 primeiros são da empresa.
	owner := icpbrasil.CNPJ(cert)
	if len(owner) != 14 || len(issuerTaxID) != 14 || owner[:8] != issuerTaxID[:8] || !icpbrasil.Trusted(cert, nil, roots, issuedAt) {
		return false
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return false
	}
	want, err := s.bytes("SignedInfo/Reference/DigestValue")
	digest := sha1.Sum(s.content.Bytes()) // algoritmo exigido pelo leiaute
	if err != nil || subtle.ConstantTimeCompare(digest[:], want) != 1 {
		return false
	}
	signature, err := s.bytes("SignatureValue")
	sum := sha1.Sum(s.info.Bytes())
	return err == nil && rsa.VerifyPKCS1v15(pub, crypto.SHA1, sum[:], signature) == nil
}

// signature reúne o que é assinado, na forma canônica, e os valores da assinatura.
type signature struct {
	content, info bytes.Buffer // infNFe e SignedInfo
	values        map[string][]string
}

// bytes lê um valor em base64, que precisa aparecer uma única vez.
func (s *signature) bytes(path string) ([]byte, error) {
	v := s.values[path]
	if len(v) != 1 {
		return nil, errUnsigned
	}
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(v[0]), ""))
}

var errUnsigned = errors.New("nota sem assinatura no formato do leiaute")

// readSignature percorre o arquivo já aceito por parseXML. Exige uma só nota e uma só
// assinatura, no lugar previsto: assim, o trecho conferido é o mesmo que foi lido.
func readSignature(data []byte) (*signature, error) {
	const body, signed = "NFe/infNFe", "NFe/Signature"
	s := &signature{values: map[string][]string{}}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var path []string
	scopes := []map[string]string{{}} // prefixo → namespace, por nível
	count := map[string]int{}
	var id string
	for {
		tok, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		// at é o caminho a partir da nota; out, o trecho assinado em que ele está.
		at := strings.TrimPrefix(strings.Join(path, "/"), "nfeProc/")
		var out *bytes.Buffer
		target := func() {
			switch {
			case at == body || strings.HasPrefix(at, body+"/"):
				out = &s.content
			case at == signed+"/SignedInfo" || strings.HasPrefix(at, signed+"/SignedInfo/"):
				out = &s.info
			default:
				out = nil
			}
		}
		target()
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			at = strings.TrimPrefix(strings.Join(path, "/"), "nfeProc/")
			target()
			parent := scopes[len(scopes)-1]
			if at == "NFe" { // a nota é assinada sozinha, antes de entrar no nfeProc
				parent = map[string]string{"": parent[""]}
			}
			scope, attrs, err := names(t, parent)
			if err != nil {
				return nil, err
			}
			scopes = append(scopes, scope)
			switch t.Name.Local {
			case "NFe", "infNFe", "Signature":
				if !strings.HasPrefix(at, "protNFe/") { // o protocolo pode ter a própria assinatura
					count[t.Name.Local]++
				}
			}
			space, inSignature := scope[t.Name.Space], at == signed || strings.HasPrefix(at, signed+"/")
			if (inSignature && space != dsig) || ((at == "NFe" || at == body) && space != namespace) {
				return nil, errUnsigned
			}
			if rest, ok := strings.CutPrefix(at, signed+"/"); ok {
				s.values[rest] = append(s.values[rest], "")
				for _, a := range attrs {
					s.values[rest+"@"+a.Name.Local] = append(s.values[rest+"@"+a.Name.Local], a.Value)
				}
			}
			if at == body {
				for _, a := range attrs {
					if a.Name.Local == "Id" {
						id = a.Value
					}
				}
			}
			if out != nil {
				if at == body || at == signed+"/SignedInfo" {
					parent = map[string]string{} // o primeiro elemento declara tudo o que herdou
				}
				writeStart(out, t.Name, attrs, scope, parent)
			}
		case xml.EndElement:
			if len(path) == 0 {
				return nil, errUnsigned
			}
			if out != nil {
				out.WriteString("</" + qualified(t.Name) + ">")
			}
			path, scopes = path[:len(path)-1], scopes[:len(scopes)-1]
		case xml.CharData:
			if out != nil {
				textEscaper.WriteString(out, string(t))
			}
			if rest, ok := strings.CutPrefix(at, signed+"/"); ok {
				v := s.values[rest]
				v[len(v)-1] += string(t)
			}
		case xml.ProcInst:
			if out != nil {
				return nil, errUnsigned
			}
		}
	}
	const ref = "SignedInfo/Reference"
	ok := len(s.values["SignedInfo"]) == 1 && count["NFe"] == 1 && count["infNFe"] == 1 && count["Signature"] == 1 && s.content.Len() > 0 && id != ""
	for path, want := range map[string][]string{
		"SignedInfo/CanonicalizationMethod@Algorithm": {c14n},
		"SignedInfo/SignatureMethod@Algorithm":        {dsig + "rsa-sha1"},
		ref + "@URI":                                  {"#" + id},
		ref + "/Transforms/Transform@Algorithm":       {dsig + "enveloped-signature", c14n},
		ref + "/DigestMethod@Algorithm":               {dsig + "sha1"},
	} {
		ok = ok && slices.Equal(s.values[path], want)
	}
	if !ok {
		return nil, errUnsigned
	}
	return s, nil
}

// names separa as declarações de namespace dos atributos.
func names(t xml.StartElement, parent map[string]string) (scope map[string]string, attrs []xml.Attr, err error) {
	scope = maps.Clone(parent)
	seen := map[xml.Name]bool{}
	for _, a := range t.Attr {
		// O valor com quebra de linha teria outra forma canônica, que o leitor não distingue.
		if seen[a.Name] || strings.ContainsAny(a.Value, "\t\r\n") {
			return nil, nil, errUnsigned
		}
		seen[a.Name] = true
		switch {
		case a.Name.Space == "" && a.Name.Local == "xmlns":
			scope[""] = a.Value
		case a.Name.Space == "xmlns":
			if a.Value == "" || a.Name.Local == "xml" || a.Name.Local == "xmlns" {
				return nil, nil, errUnsigned
			}
			scope[a.Name.Local] = a.Value
		default:
			attrs = append(attrs, a)
		}
	}
	for _, a := range attrs {
		if a.Name.Space != "" && scope[a.Name.Space] == "" {
			return nil, nil, errUnsigned
		}
	}
	if t.Name.Space != "" && scope[t.Name.Space] == "" {
		return nil, nil, errUnsigned
	}
	return scope, attrs, nil
}

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;")
)

func qualified(n xml.Name) string {
	if n.Space == "" {
		return n.Local
	}
	return n.Space + ":" + n.Local
}

// writeStart escreve a abertura na forma canônica (C14N 1.0): namespaces que mudaram,
// em ordem de prefixo, e atributos em ordem de namespace e nome.
func writeStart(out *bytes.Buffer, name xml.Name, attrs []xml.Attr, scope, parent map[string]string) {
	out.WriteString("<" + qualified(name))
	for _, prefix := range slices.Sorted(maps.Keys(scope)) {
		if scope[prefix] == parent[prefix] {
			continue
		}
		out.WriteString(" xmlns")
		if prefix != "" {
			out.WriteString(":" + prefix)
		}
		out.WriteString(`="`)
		attrEscaper.WriteString(out, scope[prefix])
		out.WriteString(`"`)
	}
	slices.SortFunc(attrs, func(a, b xml.Attr) int {
		return strings.Compare(attrOrder(a, scope), attrOrder(b, scope))
	})
	for _, a := range attrs {
		out.WriteString(" " + qualified(a.Name) + `="`)
		attrEscaper.WriteString(out, a.Value)
		out.WriteString(`"`)
	}
	out.WriteString(">")
}

func attrOrder(a xml.Attr, scope map[string]string) string {
	if a.Name.Space == "" {
		return "\x00" + a.Name.Local
	}
	return scope[a.Name.Space] + "\x00" + a.Name.Local
}

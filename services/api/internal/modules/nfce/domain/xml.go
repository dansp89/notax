package domain

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/decimal"
	"notax/api/internal/documents"
)

const (
	namespace = "http://www.portalfiscal.inf.br/nfe"
	maxDepth  = 40
	maxItems  = 990 // limite do leiaute da NF-e/NFC-e
	// Folga sobre o leiaute: impede que um arquivo pequeno gere milhares de registros.
	maxTaxGroups = 30
	maxPayments  = 100
	// Uma nota com 990 itens tem cerca de 70 mil elementos.
	maxElements = 150_000
)

type xmlNFe struct {
	Inf struct {
		ID  string `xml:"Id,attr"`
		Ide struct {
			UF       string `xml:"cUF"`
			Model    string `xml:"mod"`
			Series   string `xml:"serie"`
			Number   string `xml:"nNF"`
			IssuedAt string `xml:"dhEmi"`
			Env      string `xml:"tpAmb"`
		} `xml:"ide"`
		Issuer struct {
			xmlParty
			TradeName string     `xml:"xFant"`
			Address   xmlAddress `xml:"enderEmit"`
		} `xml:"emit"`
		Recipient *struct {
			xmlParty
			Foreign string     `xml:"idEstrangeiro"`
			Address xmlAddress `xml:"enderDest"`
		} `xml:"dest"`
		Items []struct {
			Number  string `xml:"nItem,attr"`
			Product struct {
				Code        string `xml:"cProd"`
				GTIN        string `xml:"cEAN"`
				Description string `xml:"xProd"`
				NCM         string `xml:"NCM"`
				CEST        string `xml:"CEST"`
				CFOP        string `xml:"CFOP"`
				Unit        string `xml:"uCom"`
				Quantity    string `xml:"qCom"`
				UnitPrice   string `xml:"vUnCom"`
				Gross       string `xml:"vProd"`
				Discount    string `xml:"vDesc"`
				InTotal     string `xml:"indTot"`
			} `xml:"prod"`
			Taxes xmlNode `xml:"imposto"`
		} `xml:"det"`
		Total struct {
			Products    string `xml:"vProd"`
			Discount    string `xml:"vDesc"`
			Total       string `xml:"vNF"`
			ApproxTaxes string `xml:"vTotTrib"`
		} `xml:"total>ICMSTot"`
		Payment struct {
			Items []struct {
				Method string `xml:"tPag"`
				Amount string `xml:"vPag"`
			} `xml:"detPag"`
			Change string `xml:"vTroco"`
		} `xml:"pag"`
	} `xml:"infNFe"`
	Digest string `xml:"Signature>SignedInfo>Reference>DigestValue"`
}

type xmlParty struct {
	CNPJ              string `xml:"CNPJ"`
	CPF               string `xml:"CPF"`
	Name              string `xml:"xNome"`
	StateRegistration string `xml:"IE"`
}

type xmlAddress struct {
	City string `xml:"xMun"`
	UF   string `xml:"UF"`
}

type xmlProtocol struct {
	Env      string `xml:"infProt>tpAmb"`
	Key      string `xml:"infProt>chNFe"`
	At       string `xml:"infProt>dhRecbto"`
	Protocol string `xml:"infProt>nProt"`
	Digest   string `xml:"infProt>digVal"`
	Status   string `xml:"infProt>cStat"`
}

type xmlNode struct {
	XMLName  xml.Name
	Text     string    `xml:",chardata"`
	Children []xmlNode `xml:",any"`
}

func invalidXML(message string) error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_XML", message)
}

// ParseXML lê um nfeProc (com protocolo) ou uma NFe isolada. A assinatura digital é
// conferida à parte, por SignedByIssuer.
func ParseXML(data []byte) (documents.Identification, documents.Content, error) {
	return parse(data, Model)
}

// ParseNFe faz o mesmo com a nota eletrônica (modelo 55), de leiaute igual.
func ParseNFe(data []byte) (documents.Identification, documents.Content, error) {
	return parse(data, ModelNFe)
}

func parse(data []byte, model string) (documents.Identification, documents.Content, error) {
	id, content, err := parseXML(data, model)
	var known *apperr.Error
	if err != nil && !errors.As(err, &known) {
		err = invalidXML("O arquivo não segue o formato de uma NFC-e.")
	}
	return id, content, err
}

func parseXML(data []byte, model string) (id documents.Identification, c documents.Content, err error) {
	root, err := inspect(data)
	if err != nil {
		return id, c, err
	}
	var nfe xmlNFe
	var prot *xmlProtocol
	switch {
	case root.Space != namespace:
		return id, c, invalidXML("O arquivo não é uma NFC-e.")
	case root.Local == "nfeProc":
		var proc struct {
			NFe  xmlNFe       `xml:"NFe"`
			Prot *xmlProtocol `xml:"protNFe"`
		}
		if err := xml.Unmarshal(data, &proc); err != nil {
			return id, c, err
		}
		nfe, prot = proc.NFe, proc.Prot
	case root.Local == "NFe":
		if err := xml.Unmarshal(data, &nfe); err != nil {
			return id, c, err
		}
	default:
		return id, c, invalidXML("O arquivo não é uma NFC-e.")
	}

	inf := &nfe.Inf
	if err := nfe.checkSizes(prot); err != nil {
		return id, c, err
	}
	rawKey, ok := strings.CutPrefix(inf.ID, "NFe")
	if !ok {
		return id, c, invalidXML("O arquivo não informa a chave de acesso.")
	}
	key, err := parseKey(rawKey, model)
	if err != nil {
		return id, c, err
	}
	if inf.Ide.Env != "1" {
		return id, c, NotProduction()
	}
	issuedAt, err := time.Parse(time.RFC3339, inf.Ide.IssuedAt)
	if err != nil {
		return id, c, err
	}
	issueDate, issueTime := issuedAt.Format(time.DateOnly), issuedAt.Format(time.TimeOnly)
	taxID := inf.Issuer.CNPJ + inf.Issuer.CPF
	series, err1 := strconv.Atoi(inf.Ide.Series)
	number, err2 := strconv.Atoi(inf.Ide.Number)
	if err := errors.Join(err1, err2); err != nil {
		return id, c, err
	}
	if inf.Ide.Model != key.Model() || inf.Ide.UF != key.UF() || series != key.Series() || number != key.Number() ||
		(taxID != key.IssuerTaxID() && !key.issuedByTaxOffice()) || issueDate[:7] != key.Competence() {
		return id, c, apperr.New(apperr.KindUnprocessable, "XML_KEY_MISMATCH", "Os dados do arquivo não correspondem à chave de acesso.")
	}

	p := &numbers{}
	total := p.amount(inf.Total.Total)
	id = documents.Identification{Model: model, AccessKey: string(key), UF: key.UF(), Series: series, Number: number,
		IssuerTaxID: taxID, Competence: key.Competence(), IssueDate: &issueDate, Total: &total, Source: documents.SourceXML}
	products := p.amount(inf.Total.Products)
	c = documents.Content{IssuedAt: &issuedAt, IssueTime: &issueTime, Products: &products, Discount: p.optional(inf.Total.Discount, 13, 2),
		ApproxTaxes: p.optional(inf.Total.ApproxTaxes, 13, 2), Change: p.optional(inf.Payment.Change, 13, 2), SignatureValue: nfe.Digest}

	issuer := inf.Issuer.party(documents.RoleIssuer, inf.Issuer.Address)
	issuer.TradeName = text(inf.Issuer.TradeName)
	c.Parties = append(c.Parties, issuer)
	if r := inf.Recipient; r != nil {
		party := r.party(documents.RoleRecipient, r.Address)
		if r.Foreign != "" {
			party.TaxID, party.TaxIDType = &r.Foreign, text("foreign")
		}
		c.Parties = append(c.Parties, party)
	}

	if len(inf.Items) == 0 || len(inf.Items) > maxItems {
		return id, c, invalidXML("O arquivo não tem uma lista de itens válida.")
	}
	var inTotal []decimal.Decimal
	positions := make(map[int]bool, len(inf.Items))
	for _, x := range inf.Items {
		pos, err := strconv.Atoi(x.Number)
		if err != nil || pos < 1 || pos > maxItems || positions[pos] || x.Product.Description == "" || x.Product.Code == "" || x.Product.Unit == "" {
			return id, c, invalidXML("O arquivo contém um item inválido.")
		}
		positions[pos] = true
		item := documents.Item{Position: pos, Code: x.Product.Code, Description: x.Product.Description,
			NCM: text(x.Product.NCM), CEST: text(x.Product.CEST), CFOP: text(x.Product.CFOP), Unit: x.Product.Unit,
			Quantity: p.required(x.Product.Quantity, 11, 4), UnitPrice: p.required(x.Product.UnitPrice, 11, 10),
			GrossAmount: p.amount(x.Product.Gross), DiscountAmount: p.optional(x.Product.Discount, 13, 2),
			ApproxTaxes: p.optional(x.Taxes.child("vTotTrib"), 13, 2), IncludedInTotal: x.Product.InTotal == "1"}
		if g := x.Product.GTIN; g != "SEM GTIN" {
			item.GTIN = text(g)
		}
		if item.Taxes, err = taxes(p, x.Taxes); err != nil {
			return id, c, err
		}
		if item.IncludedInTotal {
			inTotal = append(inTotal, item.GrossAmount)
		}
		c.Items = append(c.Items, item)
	}
	if len(inf.Payment.Items) > maxPayments {
		return id, c, invalidXML("O arquivo contém um pagamento inválido.")
	}
	for i, x := range inf.Payment.Items {
		if x.Method == "" {
			return id, c, invalidXML("O arquivo contém um pagamento inválido.")
		}
		c.Payments = append(c.Payments, documents.Payment{Position: i + 1, MethodCode: x.Method, Amount: p.amount(x.Amount)})
	}
	if p.err != nil {
		return id, c, p.err
	}
	if !decimal.SumEquals(products, inTotal...) {
		c.Warnings = append(c.Warnings, documents.WarningItemsTotal)
	}
	c.Authorization, err = authorization(prot, key, nfe.Digest)
	return id, c, err
}

// authorization só reconhece protocolos de autorização da mesma nota.
func authorization(prot *xmlProtocol, key AccessKey, digest string) (*documents.Authorization, error) {
	if prot == nil {
		return nil, nil
	}
	if prot.Key != string(key) || (prot.Digest != "" && prot.Digest != digest) {
		return nil, apperr.New(apperr.KindUnprocessable, "XML_PROTOCOL_MISMATCH", "O protocolo de autorização é de outra nota.")
	}
	// 100: autorizado; 150: autorizado fora do prazo.
	if prot.Env != "1" || prot.Protocol == "" || (prot.Status != "100" && prot.Status != "150") {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339, prot.At)
	if err != nil {
		return nil, err
	}
	return &documents.Authorization{Protocol: prot.Protocol, At: &at, Source: documents.StatusSourceXML}, nil
}

// checkSizes recusa textos muito maiores que os do leiaute (entre parênteses). Eles
// iriam para listas e PDF, onde um nome de megabytes prende o servidor.
func (n *xmlNFe) checkSizes(prot *xmlProtocol) error {
	ok := true
	limit := func(size int, values ...string) {
		for _, v := range values {
			ok = ok && (len(v) <= size || utf8.RuneCountInString(v) <= size)
		}
	}
	party := func(p xmlParty, a xmlAddress) {
		limit(20, p.CNPJ, p.CPF, p.StateRegistration, a.UF) // (14)
		limit(150, p.Name, a.City)                          // (60)
	}
	inf := &n.Inf
	limit(100, inf.ID, n.Digest)
	party(inf.Issuer.xmlParty, inf.Issuer.Address)
	limit(150, inf.Issuer.TradeName)
	if r := inf.Recipient; r != nil {
		party(r.xmlParty, r.Address)
		limit(40, r.Foreign) // (20)
	}
	for i := range inf.Items {
		x := &inf.Items[i].Product
		limit(150, x.Code)                               // (60)
		limit(300, x.Description)                        // (120)
		limit(20, x.GTIN, x.NCM, x.CEST, x.CFOP, x.Unit) // (14)
		ok = ok && inf.Items[i].Taxes.within(500)
	}
	for _, x := range inf.Payment.Items {
		limit(10, x.Method) // (2)
	}
	if prot != nil {
		limit(100, prot.Protocol, prot.Key, prot.Digest)
	}
	if !ok {
		return invalidXML("O arquivo contém um texto maior que o permitido em uma nota.")
	}
	return nil
}

func (n xmlNode) within(size int) bool {
	return len(n.XMLName.Local) <= size && len(strings.TrimSpace(n.Text)) <= size &&
		!slices.ContainsFunc(n.Children, func(c xmlNode) bool { return !c.within(size) })
}

// inspect recusa DTD (e, com ela, qualquer entidade), aninhamento ou quantidade
// excessivos e conteúdo malformado, antes que o arquivo vire estruturas na memória. O decodificador do Go nunca busca recursos externos.
func inspect(data []byte) (root xml.Name, err error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth, roots, elements, items := 0, 0, 0, 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if roots != 1 {
				return root, errors.New("documento sem raiz única")
			}
			return root, nil
		}
		if err != nil {
			return root, err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return root, invalidXML("O arquivo contém definições não permitidas.")
		case xml.StartElement:
			if depth == 0 {
				roots++
				root = t.Name
			}
			if depth++; depth > maxDepth {
				return root, errors.New("aninhamento excessivo")
			}
			if elements += 1 + len(t.Attr); elements > maxElements {
				return root, invalidXML("O arquivo tem mais elementos que o permitido em uma nota.")
			}
			if t.Name.Local == "det" {
				if items++; items > maxItems {
					return root, invalidXML("O arquivo não tem uma lista de itens válida.")
				}
			}
		case xml.EndElement:
			depth--
		}
	}
}

func (x xmlParty) party(role string, a xmlAddress) documents.Party {
	p := documents.Party{Role: role, Name: text(x.Name), StateRegistration: text(x.StateRegistration), City: text(a.City), UF: text(a.UF)}
	switch {
	case x.CNPJ != "":
		p.TaxID, p.TaxIDType = &x.CNPJ, text("cnpj")
	case x.CPF != "":
		p.TaxID, p.TaxIDType = &x.CPF, text("cpf")
	}
	return p
}

func text(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// numbers acumula o primeiro erro de conversão.
type numbers struct{ err error }

func (n *numbers) required(s string, i, f int) decimal.Decimal {
	d, err := decimal.Parse(s, i, f)
	if err != nil && n.err == nil {
		n.err = err
	}
	return d
}

func (n *numbers) amount(s string) decimal.Decimal { return n.required(s, 13, 2) }

func (n *numbers) optional(s string, i, f int) *decimal.Decimal {
	if s == "" {
		return nil
	}
	d := n.required(s, i, f)
	return &d
}

// taxFields indica em quais campos do leiaute cada tributo declara seus valores.
var taxFields = map[string][]struct{ tax, code, base, rate, amount string }{
	"ICMS":   {{"ICMS", "CST", "vBC", "pICMS", "vICMS"}},
	"IPI":    {{"IPI", "CST", "vBC", "pIPI", "vIPI"}},
	"PIS":    {{"PIS", "CST", "vBC", "pPIS", "vPIS"}},
	"COFINS": {{"COFINS", "CST", "vBC", "pCOFINS", "vCOFINS"}},
	"ISSQN":  {{"ISSQN", "", "vBC", "vAliq", "vISSQN"}},
	"IS":     {{"IS", "CSTIS", "vBCIS", "pIS", "vIS"}},
	"IBSCBS": {
		{"IBS_UF", "CST", "vBC", "pIBSUF", "vIBSUF"},
		{"IBS_MUN", "CST", "vBC", "pIBSMun", "vIBSMun"},
		{"CBS", "CST", "vBC", "pCBS", "vCBS"},
	},
}

// taxes registra os tributos declarados, sem calcular nada. Grupos desconhecidos
// são preservados em details, para não perder informação de novos leiautes.
func taxes(p *numbers, imposto xmlNode) ([]documents.Tax, error) {
	out := []documents.Tax{}
	if len(imposto.Children) > maxTaxGroups {
		return nil, invalidXML("O arquivo contém um item inválido.")
	}
	for _, group := range imposto.Children {
		if len(group.Children) == 0 {
			continue // vTotTrib, tratado no item
		}
		details, err := json.Marshal(group.tree())
		if err != nil {
			return nil, err
		}
		before := len(out)
		for _, f := range taxFields[group.XMLName.Local] {
			t := documents.Tax{Tax: f.tax, SituationCode: text(group.find(f.code)), BaseAmount: p.optional(group.find(f.base), 13, 2),
				Rate: p.optional(group.find(f.rate), 5, 4), Amount: p.optional(group.find(f.amount), 13, 2), Details: details}
			if f.tax == "ICMS" && t.SituationCode == nil {
				t.SituationCode = text(group.find("CSOSN"))
			}
			// Um grupo com três tributos só gera os que foram de fato declarados.
			if group.XMLName.Local == "IBSCBS" && t.Rate == nil && t.Amount == nil {
				continue
			}
			out = append(out, t)
		}
		if len(out) == before {
			out = append(out, documents.Tax{Tax: group.XMLName.Local, SituationCode: text(group.find("CST")), Details: details})
		}
	}
	return out, nil
}

func (n xmlNode) child(name string) string {
	for _, c := range n.Children {
		if c.XMLName.Local == name {
			return strings.TrimSpace(c.Text)
		}
	}
	return ""
}

func (n xmlNode) find(name string) string {
	if name == "" {
		return ""
	}
	if v := n.child(name); v != "" {
		return v
	}
	for _, c := range n.Children {
		if v := c.find(name); v != "" {
			return v
		}
	}
	return ""
}

func (n xmlNode) tree() any {
	if len(n.Children) == 0 {
		return strings.TrimSpace(n.Text)
	}
	out := map[string]any{}
	for _, c := range n.Children {
		name, value := c.XMLName.Local, c.tree()
		switch previous := out[name].(type) {
		case nil:
			out[name] = value
		case []any:
			out[name] = append(previous, value)
		default:
			out[name] = []any{previous, value}
		}
	}
	return out
}

package uf

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"

	"notax/api/internal/core/decimal"
	"notax/api/internal/documents"
	"notax/api/internal/modules/nfce/domain"
)

var (
	// ErrUnexpectedPage: a resposta não é uma nota ou o leiaute mudou.
	ErrUnexpectedPage = errors.New("a página da SEFAZ não tem o formato esperado")
	// ErrPageMismatch: a página é de outra nota ou contradiz a chave.
	ErrPageMismatch = errors.New("os dados da página não correspondem à chave de acesso")
)

const maxPageItems = 990 // limite do leiaute da NFC-e

var (
	pageNumber    = regexp.MustCompile(`Número: ([0-9]+) Série: ([0-9]+) Emissão: ([0-9]{2}/[0-9]{2}/[0-9]{4}) (?:([0-9]{2}:[0-9]{2}:[0-9]{2}) )?`)
	pageProtocol  = regexp.MustCompile(`Protocolo de Autorização: ([0-9]{15})(?: |$)`)
	pageTaxID     = regexp.MustCompile(`^(?:CNPJ|CPF): ([0-9A-Z./-]+)$`)
	pageCode      = regexp.MustCompile(`^\(Código: (.+) \)$`)
	pageDecimal   = regexp.MustCompile(`^([0-9]{1,3}(\.[0-9]{3})+|[0-9]+)(,[0-9]+)?$`)
	taxIDReplacer = strings.NewReplacer(".", "", "/", "", "-", "")
)

// ParsePage confere a página com a chave e só aproveita o que ela informa. O
// consumidor e a forma de pagamento, que nem sempre aparece, não viram dados: ficam
// só no texto que vai para o PDF. A hora vem sem fuso e é guardada como foi escrita,
// sem virar um instante.
func (amazonas) ParsePage(page []byte, key domain.AccessKey) (id documents.Identification, c documents.Content, err error) {
	root, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return id, c, ErrUnexpectedPage
	}
	header, table, totals, infos := byID(root, "u20"), byID(root, "tabResult"), byID(root, "totalNota"), byID(root, "infos")
	if header == nil || table == nil || totals == nil || infos == nil {
		return id, c, ErrUnexpectedPage
	}
	info := text(infos)
	number := pageNumber.FindStringSubmatch(info)
	shown := find(infos, func(n *html.Node) bool { return hasClass(n, "chave") })
	if number == nil || shown == nil {
		return id, c, ErrUnexpectedPage
	}
	issued, err := time.Parse("02/01/2006", number[3])
	if err != nil {
		return id, c, ErrUnexpectedPage
	}
	var taxID string
	var address []string
	for n := header.NextSibling; n != nil; n = n.NextSibling {
		if !hasClass(n, "text") {
			continue
		}
		if m := pageTaxID.FindStringSubmatch(text(n)); m != nil {
			taxID = taxIDReplacer.Replace(m[1])
		} else if address == nil {
			address = strings.Split(text(n), ",")
		}
	}
	if strings.Join(strings.Fields(text(shown)), "") != string(key) || taxID != key.IssuerTaxID() || atoi(number[1]) != key.Number() ||
		atoi(number[2]) != key.Series() || issued.Format("2006-01") != key.Competence() || !strings.Contains(info, "Ambiente de Produção") {
		return id, c, ErrPageMismatch
	}

	var total *decimal.Decimal
	declaredItems := ""
	for _, row := range all(totals, func(n *html.Node) bool { return n.Data == "div" }) {
		label, value := find(row, func(n *html.Node) bool { return n.Data == "label" }), find(row, func(n *html.Node) bool { return n.Data == "span" })
		if row == totals || label == nil || value == nil {
			continue
		}
		switch l, v := strings.ToLower(text(label)), text(value); {
		case strings.HasPrefix(l, "qtd. total de itens"):
			declaredItems = v
		case strings.HasPrefix(l, "valor a pagar"):
			total = pageAmount(v, 13, 2)
		case strings.HasPrefix(l, "valor total"):
			c.Products = pageAmount(v, 13, 2)
		case strings.HasPrefix(l, "desconto"):
			c.Discount = pageAmount(v, 13, 2)
		case strings.HasPrefix(l, "informação dos tributos totais"):
			c.ApproxTaxes = pageAmount(v, 13, 2)
		}
	}
	rows := all(table, func(n *html.Node) bool { return n.Data == "tr" })
	// A quantidade declarada denuncia uma lista lida pela metade.
	if total == nil || len(rows) == 0 || len(rows) > maxPageItems || atoi(declaredItems) != len(rows) {
		return id, c, ErrUnexpectedPage
	}
	var amounts []decimal.Decimal
	for i, row := range rows {
		item, ok := pageItem(row)
		if !ok {
			return id, c, ErrUnexpectedPage
		}
		item.Position = i + 1
		amounts = append(amounts, item.GrossAmount)
		c.Items = append(c.Items, item)
	}
	expected := []decimal.Decimal{*total}
	if c.Discount != nil {
		expected = append(expected, *c.Discount)
	}
	if !decimal.SameSum(expected, amounts) {
		c.Warnings = append(c.Warnings, documents.WarningItemsTotal)
	}

	issuer := documents.Party{Role: documents.RoleIssuer, Name: optional(text(header)), TaxID: &taxID, TaxIDType: optional("cnpj")}
	if len(taxID) == 11 {
		issuer.TaxIDType = optional("cpf")
	}
	if n := len(address); n >= 3 && strings.TrimSpace(address[n-1]) == "AM" {
		issuer.City, issuer.UF = optional(strings.TrimSpace(address[n-2])), optional("AM")
	}
	c.Parties = []documents.Party{issuer}
	c.Receipt = pageReceipt(address, totals, infos)

	// Um aviso ou cancelamento não é interpretado: a nota fica sem situação e a
	// pessoa é orientada a conferir a página.
	notice := byID(root, "avisos")
	if (notice != nil && text(notice) != "") || strings.Contains(strings.ToLower(info), "cancela") {
		c.Warnings = append(c.Warnings, documents.WarningNotice)
	} else if p := pageProtocol.FindStringSubmatch(info); p != nil {
		c.Authorization = &documents.Authorization{Protocol: p[1], Source: documents.StatusSourceSEFAZ}
	}
	date := issued.Format(time.DateOnly)
	if _, err := time.Parse(time.TimeOnly, number[4]); err == nil {
		c.IssueTime = &number[4]
	}
	return documents.Identification{Model: domain.Model, AccessKey: string(key), UF: key.UF(), Series: key.Series(), Number: key.Number(),
		IssuerTaxID: taxID, Competence: key.Competence(), IssueDate: &date, Total: total, Source: documents.SourceSEFAZ}, c, nil
}

func pageItem(row *html.Node) (documents.Item, bool) {
	field := func(class string) string {
		n := find(row, func(n *html.Node) bool { return n.Data == "span" && hasClass(n, class) })
		if n == nil {
			return ""
		}
		return text(n)
	}
	after := func(s, label string) string {
		v, _ := strings.CutPrefix(s, label)
		return strings.TrimSpace(v)
	}
	item := documents.Item{Unit: after(field("RUN"), "UN:"), IncludedInTotal: true}
	// A página repete a unidade no fim da descrição.
	item.Description = strings.TrimSpace(strings.TrimSuffix(field("txtTit"), " - "+item.Unit))
	if m := pageCode.FindStringSubmatch(field("RCod")); m != nil {
		item.Code = m[1]
	}
	quantity, price, gross := pageAmount(after(field("Rqtd"), "Qtde.:"), 11, 4), pageAmount(after(field("RvlUnit"), "Vl. Unit.:"), 11, 10), pageAmount(field("valor"), 13, 2)
	if item.Code == "" || item.Description == "" || item.Unit == "" || quantity == nil || price == nil || gross == nil {
		return item, false
	}
	item.Quantity, item.UnitPrice, item.GrossAmount = *quantity, *price, *gross
	return item, true
}

// pageAmount lê um número escrito como "1.234,56". Nulo: ausente ou ilegível.
func pageAmount(s string, intDigits, fracDigits int) *decimal.Decimal {
	if !pageDecimal.MatchString(s) {
		return nil
	}
	d, err := decimal.Parse(strings.Replace(strings.ReplaceAll(s, ".", ""), ",", ".", 1), intDigits, fracDigits)
	if err != nil {
		return nil
	}
	return &d
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' || n > 1e9 {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	if s == "" {
		return -1
	}
	return n
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// text junta os trechos de texto, com um único espaço entre as palavras.
func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode && d.Parent.Data != "script" && d.Parent.Data != "style" {
			b.WriteString(d.Data)
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func all(n *html.Node, match func(*html.Node) bool) (out []*html.Node) {
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && match(d) {
			out = append(out, d)
		}
	}
	return out
}

func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && match(d) {
			return d
		}
	}
	return nil
}

func byID(n *html.Node, id string) *html.Node {
	return find(n, func(n *html.Node) bool { return attr(n, "id") == id })
}

func hasClass(n *html.Node, class string) bool {
	for _, c := range strings.Fields(attr(n, "class")) {
		if c == class {
			return true
		}
	}
	return false
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func (amazonas) FormError(page []byte) string {
	root, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return ""
	}
	if n := byID(root, "msgErro"); n != nil {
		message := []rune(text(n))
		return string(message[:min(len(message), 200)])
	}
	return ""
}

var longDigits = regexp.MustCompile(`[0-9]{5,}`)

// Outline descreve só a estrutura de uma página não reconhecida, para o registro
// de erros: nenhum texto nem número da nota.
func Outline(page []byte) string {
	root, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return "ilegível"
	}
	var out []string
	for _, n := range all(root, func(n *html.Node) bool {
		return attr(n, "id") != "" || attr(n, "src") != "" || n.Data == "form" || n.Data == "iframe"
	}) {
		src, _, _ := strings.Cut(attr(n, "src")+attr(n, "action"), "?")
		if strings.HasPrefix(src, "data:") {
			src = "data:"
		}
		out = append(out, longDigits.ReplaceAllString(n.Data+"#"+attr(n, "id")+" "+src, "N"))
		if len(out) == 60 {
			break
		}
	}
	return strings.Join(out, "; ")
}

const (
	maxReceiptLines = 40
	maxReceiptText  = 300
)

func pageReceipt(address []string, totals, infos *html.Node) *documents.Receipt {
	r := &documents.Receipt{Totals: []documents.ReceiptLine{}, Sections: []documents.ReceiptSection{}}
	parts := make([]string, 0, len(address))
	for _, a := range address {
		if a = strings.TrimSpace(a); a != "" {
			parts = append(parts, a)
		}
	}
	r.Address = clip(strings.Join(parts, ", "))
	for _, row := range all(totals, func(n *html.Node) bool { return n.Data == "div" }) {
		label, value := find(row, func(n *html.Node) bool { return n.Data == "label" }), find(row, func(n *html.Node) bool { return n.Data == "span" })
		// A página mostra "NaN" quando não há troco.
		if label == nil || value == nil || text(value) == "" || text(value) == "NaN" || len(r.Totals) == maxReceiptLines {
			continue
		}
		name := strings.TrimSpace(strings.TrimRight(text(label), ": "))
		r.Totals = append(r.Totals, documents.ReceiptLine{Label: clip(name), Value: clip(strings.TrimRight(text(value), ": "))})
	}
	for _, title := range all(infos, func(n *html.Node) bool { return n.Data == "h4" }) {
		s := documents.ReceiptSection{Title: clip(text(title)), Lines: []string{}}
		for n := title.NextSibling; n != nil && n.Data != "h4"; n = n.NextSibling {
			s.Lines = append(s.Lines, textLines(n)...)
		}
		if s.Lines = s.Lines[:min(len(s.Lines), maxReceiptLines)]; len(s.Lines) > 0 && len(r.Sections) < 10 {
			r.Sections = append(r.Sections, s)
		}
	}
	return r
}

// textLines separa o texto nas quebras de linha da página.
func textLines(n *html.Node) (out []string) {
	var b strings.Builder
	flush := func() {
		if s := strings.Join(strings.Fields(b.String()), " "); s != "" {
			out = append(out, clip(s))
		}
		b.Reset()
	}
	for d := range n.Descendants() {
		switch {
		case d.Type == html.ElementNode && (d.Data == "br" || d.Data == "li" || d.Data == "p" || d.Data == "div"):
			flush()
		case d.Type == html.TextNode && d.Parent.Data != "script" && d.Parent.Data != "style":
			b.WriteString(d.Data + " ")
		}
	}
	flush()
	return out
}

func clip(s string) string {
	r := []rune(s)
	return string(r[:min(len(r), maxReceiptText)])
}

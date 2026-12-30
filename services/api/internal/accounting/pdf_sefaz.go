package accounting

import (
	"bytes"
	_ "embed" // logo da NFC-e
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strconv"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"

	"notax/api/internal/core/decimal"
	"notax/api/internal/documents"
)

// Marca pública da NFC-e, a mesma que a consulta da SEFAZ-AM mostra.
//
//go:embed nfce-logo.png
var nfceLogoFile []byte

// nfceLogo tem o fundo já branco: com transparência, cada PDF teria de reprocessá-la.
var nfceLogo = func() []byte {
	in, err := png.Decode(bytes.NewReader(nfceLogoFile))
	if err != nil {
		panic(err) // impossível: o arquivo está embutido
	}
	flat := image.NewRGBA(in.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), in, in.Bounds().Min, draw.Over)
	var out bytes.Buffer
	if err := png.Encode(&out, flat); err != nil {
		panic(err)
	}
	return out.Bytes()
}()

// Layout é o desenho do PDF da nota. O conteúdo é o mesmo nos dois.
type Layout string

const (
	LayoutNotaX Layout = "notax"
	LayoutSEFAZ Layout = "sefaz"
)

// HasSEFAZLayout: o desenho da consulta só existe para NFC-e com itens.
func HasSEFAZLayout(d documents.Detail) bool { return d.Model == "65" && len(d.Items) > 0 }

const (
	slipWidth = 112.0
	slipLeft  = (210 - slipWidth) / 2
	slipPad   = 1.5
	slipInner = slipWidth - 2*slipPad
	logoWidth = 15.0
	logoRoom  = logoWidth + 2 // de cada lado, para o texto seguir no centro
)

var (
	slipBlue  = rgb{52, 84, 122}
	slipInk   = rgb{51, 51, 51}
	slipFrame = rgb{170, 170, 170}
)

// slip desenha caixas que continuam na página seguinte.
type slip struct {
	*page
	top float64
}

// SEFAZPDF organiza a nota como a página de consulta da SEFAZ-AM. O rodapé padrão diz
// que a cópia é do NotaX: o arquivo não é um documento emitido pela SEFAZ.
func SEFAZPDF(d documents.Detail, o PDFOptions, at time.Time) ([]byte, error) {
	r := receiptOf(d)
	p := &slip{page: newPage("NFC-e "+integer(d.Number)+" "+issuerName(d.Summary), o.footer("Cópia gerada pelo NotaX com os dados da nota, no formato da consulta da SEFAZ-AM. Não substitui o documento fiscal."), o.side(d), at)}
	p.SetAutoPageBreak(false, 0)
	p.SetXY(pageMargin, pageMargin)
	p.font("", 8, slipInk)
	p.CellFormat(contentWidth, 5, p.tr("DOCUMENTO AUXILIAR DA NOTA FISCAL DE CONSUMIDOR ELETRÔNICA"), "", 1, "C", false, 0, "")
	p.SetY(p.GetY() + 5)

	p.open()
	if d.FiscalStatus == documents.FiscalCancelled {
		p.paragraph("B", 10, 5, red, "C", "NOTA CANCELADA")
	}
	kind, top := fpdf.ImageOptions{ImageType: "PNG"}, p.GetY()
	p.RegisterImageOptionsReader("nfce", kind, bytes.NewReader(nfceLogo))
	p.ImageOptions("nfce", slipLeft+slipPad, top+0.8, logoWidth, 0, false, kind, 0, "")
	p.SetY(top + 2)
	p.centered("B", 8.5, 4, slipBlue, issuerLegalName(d))
	p.centered("", 6.5, 3.2, slipInk, "CNPJ: "+taxID(d.IssuerTaxID))
	p.centered("", 6.5, 3.2, slipInk, r.Address)
	p.SetY(max(p.GetY()+2, top+13))
	for _, i := range d.Items {
		p.item(i)
	}
	p.SetY(p.GetY() + 3)
	for _, x := range r.Totals {
		p.total(x)
	}
	p.close()
	p.SetY(p.GetY() + 2)

	p.open()
	for _, s := range r.Sections {
		p.room(12)
		p.SetY(p.GetY() + 1)
		p.paragraph("B", 7, 4.5, rgb{}, "L", s.Title)
		p.dashes()
		p.SetY(p.GetY() + 0.8)
		for _, l := range s.Lines {
			p.rich(slipLeft+slipPad+1, slipInner-1, 3.6, p.room, func(s span) (string, float64, rgb) {
				if s.bold {
					return "B", 6.5, slipInk
				}
				return "", 6.5, slipInk
			}, spans(s.Title, l))
		}
	}
	p.close()
	return p.bytes()
}

func issuerLegalName(d documents.Detail) string {
	for _, x := range d.Parties {
		if x.Role == documents.RoleIssuer && x.Name != nil {
			return *x.Name
		}
	}
	return issuerName(d.Summary)
}

// receiptOf usa o texto da página oficial ou, em uma nota vinda do XML, monta as
// mesmas linhas com os dados dela.
func receiptOf(d documents.Detail) documents.Receipt {
	if d.Receipt != nil {
		r := *d.Receipt
		r.Totals = withChange(r.Totals)
		return r
	}
	var r documents.Receipt
	for _, x := range d.Parties {
		if x.Role == documents.RoleIssuer && x.City != nil && x.UF != nil {
			r.Address = *x.City + ", " + *x.UF
		}
	}
	add := func(label string, v *decimal.Decimal) {
		if v != nil {
			r.Totals = append(r.Totals, documents.ReceiptLine{Label: label, Value: strings.TrimPrefix(money(*v), "R$ ")})
		}
	}
	r.Totals = append(r.Totals, documents.ReceiptLine{Label: "Qtd. total de itens", Value: strconv.Itoa(len(d.Items))})
	if d.DiscountAmount != nil && strings.Trim(string(*d.DiscountAmount), "0.") != "" {
		add("Valor total R$", d.ProductsAmount)
		add("Descontos R$", d.DiscountAmount)
	}
	add("Valor a pagar R$", d.TotalAmount)
	if len(d.Payments) > 0 {
		r.Totals = append(r.Totals, documents.ReceiptLine{Label: "Forma de pagamento", Value: "Valor pago R$"})
		for _, x := range d.Payments {
			add(label(paymentLabels, x.MethodCode), &x.Amount)
		}
		add("Troco", d.ChangeAmount)
		r.Totals = withChange(r.Totals)
	}
	add("Informação dos Tributos Totais Incidentes (Lei Federal 12.741/2012) R$", d.ApproxTaxesAmount)

	issued := date(d.IssueDate)
	if d.IssuedAt != nil {
		issued = d.IssuedAt.In(manaus).Format("02/01/2006 15:04:05")
	}
	general := []string{fmt.Sprintf("Número: %s Série: %s Emissão: %s", integer(d.Number), integer(d.Series), issued)}
	if d.AuthorizationProtocol != nil {
		line := "Protocolo de Autorização: " + *d.AuthorizationProtocol
		if d.AuthorizedAt != nil {
			line += " " + d.AuthorizedAt.In(manaus).Format("02/01/2006 15:04:05")
		}
		general = append(general, line)
		if d.FiscalStatusSource != nil && *d.FiscalStatusSource == documents.StatusSourceXML {
			note := "Protocolo lido do arquivo da nota, sem assinatura conferida."
			if d.SignatureVerified {
				note = "Protocolo lido do arquivo da nota, com a assinatura do emitente conferida."
			}
			general = append(general, note)
		}
	}
	r.Sections = []documents.ReceiptSection{{Title: "Informações gerais da Nota", Lines: general}, {Title: "Chave de acesso", Lines: []string{formatKey(d.AccessKey)}}}
	return r
}

func (p *slip) open() { p.top = p.GetY() }

func (p *slip) frame() {
	p.SetDrawColor(slipFrame[0], slipFrame[1], slipFrame[2])
	p.SetLineWidth(0.25)
	p.RoundedRect(slipLeft, p.top, slipWidth, p.GetY()-p.top, 1.2, "1234", "D")
}

func (p *slip) close() {
	p.SetY(p.GetY() + 1)
	p.frame()
}

// room garante a altura pedida; sem ela, a caixa continua na próxima página.
func (p *slip) room(height float64) {
	if p.GetY()+height <= pageBottom {
		return
	}
	p.frame()
	p.AddPage()
	p.SetY(pageMargin)
	p.open()
	p.SetY(pageMargin + 1)
}

func (p *slip) dashes() {
	p.SetDrawColor(slipFrame[0], slipFrame[1], slipFrame[2])
	p.SetLineWidth(0.2)
	p.SetDashPattern([]float64{0.8, 0.8}, 0)
	p.Line(slipLeft+slipPad, p.GetY(), slipLeft+slipWidth-slipPad, p.GetY())
	p.SetDashPattern([]float64{}, 0)
}

func (p *slip) wrap(s string, width float64) (out []string) {
	for _, l := range p.SplitLines([]byte(p.tr(s)), width) {
		out = append(out, string(l))
	}
	return out
}

// centered escreve no cabeçalho, sem passar por cima da logo.
func (p *slip) centered(style string, size, height float64, c rgb, s string) {
	p.font(style, size, c)
	for _, l := range p.wrap(s, slipInner-2*logoRoom) {
		p.SetX(slipLeft + slipPad + logoRoom)
		p.CellFormat(slipInner-2*logoRoom, height, l, "", 1, "C", false, 0, "")
	}
}

func (p *slip) paragraph(style string, size, height float64, c rgb, align, s string) {
	if s == "" {
		return
	}
	p.font(style, size, c)
	for _, l := range p.wrap(s, slipInner) {
		p.room(height)
		p.font(style, size, c) // a troca de página muda a fonte
		p.SetX(slipLeft + slipPad)
		p.CellFormat(slipInner, height, l, "", 1, align, false, 0, "")
	}
}

func (p *slip) item(i documents.Item) {
	const right, height = 26.0, 4.6
	left := slipInner - right
	p.font("B", 10, slipBlue)
	name := p.wrap(i.Description, left)
	code := p.tr("(Código: " + i.Code + ")")
	// O código segue o nome na mesma linha, quando cabe.
	last := p.GetStringWidth(name[len(name)-1]) + 1.5
	p.font("", 10, slipInk)
	inline := last+p.GetStringWidth(code)+2 <= left
	lines := len(name) + 1
	if !inline {
		lines++
	}
	p.room(float64(max(lines, 2))*height + 2)
	p.dashes()
	y, x := p.GetY()+0.6, slipLeft+slipPad
	cell := func(style string, c rgb, x, y, width float64, align, s string) {
		p.font(style, 10, c)
		p.SetXY(x, y)
		p.CellFormat(width, height, s, "", 0, align, false, 0, "")
	}
	for n, l := range name {
		cell("B", slipBlue, x, y+float64(n)*height, left, "L", l)
	}
	row := y + float64(len(name))*height
	if inline {
		cell("", slipInk, x+last, row-height, left-last, "L", code)
	} else {
		cell("", slipInk, x, row, left, "L", p.fit("(Código: "+i.Code+")", left))
		row += height
	}
	at := x
	for _, part := range [][2]string{{"Qtde.: ", quantity(i.Quantity) + "  "}, {"UN: ", i.Unit + "  "}, {"Vl. Unit.: ", unitPrice(i.UnitPrice)}} {
		p.font("B", 10, slipInk)
		width := p.GetStringWidth(part[0])
		cell("B", slipInk, at, row, width, "L", part[0])
		at += width
		p.font("", 10, slipInk)
		cell("", slipInk, at, row, 0, "L", p.tr(part[1]))
		at += p.GetStringWidth(p.tr(part[1]))
	}
	cell("B", slipBlue, x+left, y, right, "R", "Vl. Total")
	cell("B", slipBlue, x+left, y+height, right, "R", strings.TrimPrefix(money(i.GrossAmount), "R$ "))
	p.SetY(max(row+height, y+2*height) + 0.8)
}

func (p *slip) total(x documents.ReceiptLine) {
	const right = 25.0
	style, valueStyle, size, height, c := "", "", 6.5, 4.4, slipInk
	name, value := x.Label, x.Value
	switch l := strings.ToLower(x.Label); {
	case strings.HasPrefix(l, "valor a pagar"):
		style, valueStyle, size, height, c = "B", "B", 8.5, 5, slipBlue
		name += ":"
	case strings.HasPrefix(l, "forma de pagamento"):
		style, valueStyle, c = "B", "B", slipBlue
		name, value = name+":", value+":"
	case strings.HasPrefix(l, "informação dos tributos"):
		style = "B"
	case strings.HasPrefix(l, "qtd."), strings.HasPrefix(l, "valor total"), strings.HasPrefix(l, "desconto"):
		style, c = "B", slipBlue
		name += ":"
	}
	p.room(height)
	p.dashes()
	y := p.GetY()
	p.font(style, min(size, 7), c)
	p.SetXY(slipLeft+slipPad, y)
	p.CellFormat(slipInner-right, height, p.fit(name, slipInner-right), "", 0, "R", false, 0, "")
	if valueStyle == "" {
		c = slipInk
	}
	p.font(valueStyle, size, c)
	p.CellFormat(right, height, p.fit(value, right), "", 0, "R", false, 0, "")
	p.SetY(y + height)
}

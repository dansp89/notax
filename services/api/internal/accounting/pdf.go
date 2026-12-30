package accounting

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/text/encoding/charmap"

	"notax/api/internal/core/decimal"
	"notax/api/internal/documents"
)

// O resumo é para ler: além destes números, ele aponta para as planilhas, que têm tudo.
const (
	maxPDFIssuers = 200
	maxPDFNotes   = 5000
)

func money(d decimal.Decimal) string {
	whole, frac, _ := strings.Cut(string(d), ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return "R$ " + b.String() + "," + (frac + "00")[:2]
}

func optionalMoney(d *decimal.Decimal) string {
	if d == nil {
		return "Não informado"
	}
	return money(*d)
}

// quantity tira os zeros à direita: 2,0000 vira 2.
func quantity(d decimal.Decimal) string {
	whole, frac, _ := strings.Cut(string(d), ".")
	if frac = strings.TrimRight(frac, "0"); frac != "" {
		return whole + "," + frac
	}
	return whole
}

// unitPrice mostra pelo menos os centavos e, se houver, as demais casas.
func unitPrice(d decimal.Decimal) string {
	whole, frac, _ := strings.Cut(string(d), ".")
	frac = strings.TrimRight(frac, "0")
	if len(frac) <= 2 {
		return strings.TrimPrefix(money(d), "R$ ")
	}
	return whole + "," + frac
}

var months = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}

// formatCompetence escreve "2026-01" como "janeiro de 2026", igual à tela.
func formatCompetence(c string) string {
	n, err := strconv.Atoi(c[5:])
	if err != nil || n < 1 || n > 12 {
		return c
	}
	return months[n-1] + " de " + c[:4]
}

type rgb [3]int

var (
	ink    = rgb{28, 25, 23}
	muted  = rgb{110, 104, 100}
	line   = rgb{225, 220, 216}
	soft   = rgb{250, 246, 243}
	orange = rgb{207, 74, 8} // o mesmo das telas
	red    = rgb{185, 28, 28}
	white  = rgb{255, 255, 255}
)

const (
	pageMargin   = 15.0
	contentWidth = 210 - 2*pageMargin
	pageBottom   = 297 - 18.0
	maxText      = 10_000
)

// cp1252 é a codificação das fontes padrão do PDF, suficiente para o português. O que
// não existe nela vira um ponto. Nenhum texto legítimo passa de maxText; o que passar é
// cortado, para que uma nota adulterada não gere milhares de páginas.
func cp1252(s string) string {
	out := make([]byte, 0, min(len(s), maxText))
	for _, r := range s {
		if len(out) == maxText {
			break
		}
		c, ok := charmap.Windows1252.EncodeRune(r)
		if !ok {
			c = '.'
		}
		out = append(out, c)
	}
	return string(out)
}

// page reúne o desenho comum ao resumo e às notas.
type page struct {
	*fpdf.Fpdf
	tr func(string) string
}

// newPage começa um PDF. side, opcional, devolve o texto lateral de cada folha.
func newPage(title, footer string, side func(sheet int) []string, at time.Time) *page {
	pdf := fpdf.New("P", "mm", "A4", "")
	p := &page{pdf, cp1252}
	pdf.SetTitle(title, true)
	pdf.SetCreator("NotaX", true)
	pdf.SetCreationDate(at)
	pdf.SetModificationDate(at)
	pdf.SetMargins(pageMargin, pageMargin, pageMargin)
	pdf.SetAutoPageBreak(true, 297-pageBottom)
	pdf.AliasNbPages("")
	pdf.SetFooterFunc(func() {
		if side != nil {
			p.sideText(side(pdf.PageNo()))
		}
		pdf.SetY(-13)
		p.font("", 7.5, muted)
		pdf.CellFormat(contentWidth-25, 5, p.fit(footer, contentWidth-25), "", 0, "L", false, 0, "")
		pdf.CellFormat(25, 5, p.tr(fmt.Sprintf("Página %d de {nb}", pdf.PageNo())), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()
	return p
}

// sideText escreve deitado na margem direita, de baixo para cima. A esquerda fica
// livre para os furos de quem arquiva as folhas.
func (p *page) sideText(lines []string) {
	const height, length = 3.6, 297 - 2*12.0
	const x = 198.0
	for i, l := range lines {
		p.TransformBegin()
		p.TransformRotate(90, x+float64(i)*height, 297-12)
		p.SetXY(x+float64(i)*height, 297-12)
		p.font("", 7, muted)
		p.CellFormat(length, height, p.fit(l, length), "", 0, "C", false, 0, "")
		p.TransformEnd()
	}
}

func (p *page) font(style string, size float64, c rgb) {
	p.SetFont("Helvetica", style, size)
	p.SetTextColor(c[0], c[1], c[2])
}

func (p *page) fill(c rgb) { p.SetFillColor(c[0], c[1], c[2]) }

// fit traduz e corta o texto para caber na largura.
func (p *page) fit(s string, width float64) string {
	s = p.tr(s)
	return s[:max(p.fitting(s, width-2), min(len(s), 1))]
}

// fitting diz quantos caracteres já traduzidos cabem na largura. Para no primeiro que
// não cabe: o custo não depende do tamanho do texto.
func (p *page) fitting(s string, width float64) int {
	used := 0.0
	for i := range len(s) { // cp1252: um byte por caractere
		if used += p.GetStringWidth(s[i : i+1]); used > width+1e-6 {
			return i
		}
	}
	return len(s)
}

func (p *page) text(style string, size, height float64, c rgb, s string) {
	p.font(style, size, c)
	p.MultiCell(0, height, p.tr(s), "", "L", false)
}

func (p *page) room(height float64) {
	if p.GetY()+height > pageBottom {
		p.AddPage()
	}
}

func (p *page) heading(s string) {
	p.Ln(5)
	if p.GetY() > pageBottom-22 { // o título não fica sozinho no fim da página
		p.AddPage()
	}
	p.text("B", 11.5, 7, orange, s)
}

// banner abre o documento: nome, contexto e, à direita, o valor principal.
func (p *page) banner(title, subtitle, label, value string) {
	const height = 24.0
	y := p.GetY()
	p.fill(orange)
	p.Rect(pageMargin, y, contentWidth, height, "F")
	p.font("", 9, white)
	p.SetXY(pageMargin+5, y+3.5)
	p.CellFormat(115, 4, p.fit(subtitle, 115), "", 0, "L", false, 0, "")
	p.CellFormat(contentWidth-125, 4, p.tr(label), "", 0, "R", false, 0, "")
	p.SetXY(pageMargin+5, y+10)
	size := 15.0
	for p.font("B", size, white); size > 10 && p.GetStringWidth(p.tr(title)) > 113; p.font("B", size, white) {
		size-- // um nome comprido diminui antes de ser cortado
	}
	p.CellFormat(115, 9, p.fit(title, 115), "", 0, "L", false, 0, "")
	p.font("B", 15, white)
	p.CellFormat(contentWidth-125, 9, p.fit(value, contentWidth-125), "", 0, "R", false, 0, "")
	p.SetXY(pageMargin, y+height+3)
}

type column struct {
	title string
	width float64
	align string
}

// codeMark separa, na coluna wrap, o texto principal do código, que sai menor e em cinza.
const codeMark = "\x1f"

// table repete o cabeçalho a cada página e quebra a coluna wrap em linhas. O negrito
// fica só para o nome, o valor da nota e os títulos: aqui, a cor é que separa os dados.
func (p *page) table(cols []column, wrap int, rows func(add func(c rgb, cells ...string))) {
	p.SetDrawColor(line[0], line[1], line[2])
	header := func() {
		p.fill(soft)
		p.font("", 8, muted)
		for _, c := range cols {
			p.CellFormat(c.width, 6.5, p.fit(c.title, c.width), "B", 0, c.align, true, 0, "")
		}
		p.Ln(-1)
	}
	header()
	rows(func(color rgb, cells ...string) {
		var lines [][]byte
		code, codeAt := "", 0.0
		if wrap >= 0 {
			width := cols[wrap].width
			text, rest, _ := strings.Cut(cells[wrap], codeMark)
			p.font("", 7.5, muted)
			code = p.fit(rest, width)
			codeWidth := p.GetStringWidth(code)
			p.font("", 8.5, color)
			lines = p.SplitLines([]byte(p.tr(text)), width)
			if code != "" {
				if len(lines) > 0 {
					codeAt = p.GetStringWidth(string(lines[len(lines)-1])) + 1.5
				}
				if len(lines) == 0 || codeAt+codeWidth > width-2 { // não cabe ao lado: desce
					lines, codeAt = append(lines, nil), 0
				}
			}
		}
		height := float64(max(len(lines), 1))*4 + 2
		if p.GetY()+height > pageBottom {
			p.AddPage()
			header()
		}
		y, x := p.GetY(), pageMargin
		for i, c := range cols {
			p.font("", 8.5, color)
			if i == wrap {
				for n, l := range lines {
					p.SetXY(x, y+1+float64(n)*4)
					p.CellFormat(c.width, 4, string(l), "", 0, c.align, false, 0, "")
				}
				if code != "" {
					p.font("", 7.5, muted)
					p.SetXY(x+codeAt, y+1+float64(len(lines)-1)*4)
					p.CellFormat(c.width-codeAt, 4, code, "", 0, "L", false, 0, "")
				}
			} else {
				p.SetXY(x, y+1)
				p.CellFormat(c.width, 4, p.fit(cells[i], c.width), "", 0, c.align, false, 0, "")
			}
			x += c.width
		}
		p.Line(pageMargin, y+height, pageMargin+contentWidth, y+height)
		p.SetXY(pageMargin, y+height)
	})
}

// facts mostra pares de rótulo e valor; vazios são omitidos.
func (p *page) facts(pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			continue
		}
		p.font("", 8.5, muted)
		if p.GetY()+5 > pageBottom {
			p.AddPage()
			p.font("", 8.5, muted)
		}
		width := max(48, p.GetStringWidth(p.tr(pairs[i]))+4)
		p.CellFormat(width, 5, p.tr(pairs[i]), "", 0, "L", false, 0, "")
		p.font("", 9, ink)
		p.MultiCell(contentWidth-width, 5, p.tr(pairs[i+1]), "", "L", false)
	}
}

func (p *page) bytes() ([]byte, error) {
	var out bytes.Buffer
	if err := p.Output(&out); err != nil {
		return nil, fmt.Errorf("gerar PDF: %w", err)
	}
	return out.Bytes(), nil
}

func issuerName(d documents.Summary) string {
	if d.IssuerName != nil {
		return *d.IssuerName
	}
	return "Emitente não informado"
}

// summaryPDF resume o pacote para leitura humana; os dados completos ficam nos CSV.
func summaryPDF(m manifest, docs []documents.Summary) ([]byte, error) {
	s := m.Summary
	p := newPage("Resumo de compras de "+formatCompetence(m.Competence), fmt.Sprintf("NotaX. Pacote %s, versão %d", m.PackageID, m.Version), nil, m.GeneratedAt)
	p.banner(m.Workspace.Name, "RESUMO DE COMPRAS DE "+strings.ToUpper(formatCompetence(m.Competence)), "TOTAL DE COMPRAS", money(s.TotalAmount))
	p.text("", 8.5, 5, muted, fmt.Sprintf("Versão %d, gerada por %s em %s (horário de Manaus).", m.Version, m.GeneratedBy, m.GeneratedAt.In(manaus).Format("02/01/2006 às 15:04")))

	two := func(title, value string) []column {
		return []column{{title, contentWidth - 45, "L"}, {value, 45, "R"}}
	}
	p.heading("Totais")
	p.table(two("Informação", "Valor"), -1, func(add func(rgb, ...string)) {
		add(ink, "Total de compras das notas com valor informado", money(s.TotalAmount))
		add(ink, "Notas", strconv.Itoa(s.DocumentCount))
		add(ink, "Notas com os dados completos", strconv.Itoa(s.CompleteCount))
		add(ink, "Notas revisadas", strconv.Itoa(s.ReviewedCount))
		add(ink, "Notas sem valor informado, fora do total", strconv.Itoa(s.WithoutTotalCount))
		add(ink, "Itens", strconv.Itoa(s.ItemCount))
	})
	if len(s.Pending) > 0 {
		p.heading("Pendências")
		p.text("", 8.5, 5, muted, "Uma nota pode ter mais de uma pendência. A lista completa está em "+sheetsFolder+"pendencias.csv.")
		p.table(two("Pendência", "Notas"), -1, func(add func(rgb, ...string)) {
			for _, x := range s.Pending {
				add(ink, label(pendingLabels, x.Code), strconv.Itoa(x.DocumentCount))
			}
		})
	}
	p.heading("Emitentes")
	p.table([]column{{"Emitente", 84, "L"}, {"CNPJ/CPF", 42, "L"}, {"Notas", 18, "R"}, {"Total", 36, "R"}}, 0, func(add func(rgb, ...string)) {
		for i, x := range s.Issuers {
			if i == maxPDFIssuers {
				add(muted, fmt.Sprintf("Mais %d emitentes em %scompras.csv", len(s.Issuers)-i, sheetsFolder), "", "", "")
				break
			}
			name := str(x.Name)
			if name == "" {
				name = "Não informado"
			}
			add(ink, name, taxID(x.TaxID), strconv.Itoa(x.DocumentCount), money(x.TotalAmount))
		}
	})
	if len(docs) > 0 {
		p.heading("Notas")
		p.table([]column{{"Emissão", 21, "L"}, {"Nota", 31, "L"}, {"Emitente", 66, "L"}, {"Situação", 32, "L"}, {"Valor", 30, "R"}}, 2, func(add func(rgb, ...string)) {
			for _, d := range docs {
				color, total := ink, "Sem valor"
				if d.TotalAmount != nil {
					total = money(*d.TotalAmount)
				}
				if d.FiscalStatus == documents.FiscalCancelled {
					color = red
				}
				add(color, date(d.IssueDate), modelName(d.Model)+" "+integer(d.Number), issuerName(d), shortStatus(d), total)
			}
			if rest := s.DocumentCount - len(docs); rest > 0 {
				add(muted, "", "", fmt.Sprintf("Mais %d notas em documentos.csv", rest), "", "")
			}
		})
	}
	if len(s.Taxes) > 0 {
		p.heading("Tributos declarados nas notas")
		p.text("", 8.5, 5, muted, "Somas dos valores declarados nas notas. Não são créditos recuperáveis: qualquer aproveitamento depende de análise contábil.")
		p.table(two("Tributo", "Valor declarado"), -1, func(add func(rgb, ...string)) {
			for _, t := range s.Taxes {
				add(ink, label(taxLabels, t.Tax), money(t.Amount))
			}
		})
	}
	return p.bytes()
}

func shortStatus(d documents.Summary) string {
	switch {
	case d.FiscalStatus == documents.FiscalCancelled:
		return "Cancelada"
	case d.HasContent():
		return "Completa"
	}
	return "Incompleta"
}

// NotePDF desenha uma nota só com o que a fonte informou. Não imita o DANFE: é
// uma cópia para leitura, e o rodapé padrão diz isso.
func NotePDF(d documents.Detail, o PDFOptions, at time.Time) ([]byte, error) {
	title := modelName(d.Model) + " " + integer(d.Number)
	p := newPage(title+" "+issuerName(d.Summary), o.footer("Cópia para leitura gerada pelo NotaX. Não substitui o documento fiscal."), o.side(d), at)
	p.banner(issuerName(d.Summary), fmt.Sprintf("%s nº %s, série %s", modelName(d.Model), integer(d.Number), integer(d.Series)), "VALOR TOTAL", optionalMoney(d.TotalAmount))

	if d.FiscalStatus == documents.FiscalCancelled {
		p.text("B", 11, 7, red, "NOTA CANCELADA. Fora dos totais do mês.")
	}
	issued := date(d.IssueDate)
	if d.IssuedAt != nil {
		if local := d.IssuedAt.In(manaus); local.Format("02/01/2006") == issued { // outro fuso: vale só a data do documento
			issued += " às " + local.Format("15:04") + " (horário de Manaus)"
		}
	}
	var issuer, recipient documents.Party
	for _, x := range d.Parties {
		if x.Role == documents.RoleIssuer {
			issuer = x
		} else {
			recipient = x
		}
	}
	place := func(x documents.Party) string {
		if x.City != nil && x.UF != nil {
			return *x.City + "/" + *x.UF
		}
		return str(x.City) + str(x.UF)
	}
	address, city := "", place(issuer)
	if d.Receipt != nil && d.Receipt.Address != "" {
		address, city = d.Receipt.Address, "" // a cidade já faz parte dele
	}
	p.facts("Emissão", issued, "Razão social", str(issuer.Name), "CNPJ/CPF do emitente", taxID(d.IssuerTaxID), "Inscrição estadual", str(issuer.StateRegistration),
		"Endereço", address, "Cidade", city, "Comprador", str(recipient.Name), "CNPJ/CPF do comprador", taxID(recipient.TaxID))

	p.heading(fmt.Sprintf("Itens (%d)", len(d.Items)))
	if len(d.Items) == 0 {
		p.text("", 9, 5, muted, "Os itens não foram informados. Falta a consulta à SEFAZ.")
	} else {
		p.table([]column{{"#", 9, "L"}, {"Descrição", 77, "L"}, {"Qtde.", 19, "R"}, {"Un.", 12, "L"}, {"Valor unit.", 22, "R"}, {"Desconto", 18, "R"}, {"Total", 23, "R"}}, 1, func(add func(rgb, ...string)) {
			for _, i := range d.Items {
				discount := ""
				if i.DiscountAmount != nil && strings.Trim(string(*i.DiscountAmount), "0.") != "" {
					discount = strings.TrimPrefix(money(*i.DiscountAmount), "R$ ")
				}
				add(ink, strconv.Itoa(i.Position), i.Description+codeMark+i.Code, quantity(i.Quantity), i.Unit, unitPrice(i.UnitPrice), discount, strings.TrimPrefix(money(i.GrossAmount), "R$ "))
			}
		})
	}

	p.heading("Valores e pagamento")
	optional := func(x *decimal.Decimal) string {
		if x == nil {
			return ""
		}
		return money(*x)
	}
	if d.Receipt != nil && len(d.Receipt.Totals) > 0 {
		for _, x := range withChange(d.Receipt.Totals) {
			if strings.HasPrefix(strings.ToLower(x.Label), "forma de pagamento") && !strings.ContainsAny(x.Value, "0123456789") { // só o título da coluna de pagamento
				continue
			}
			if x.Label == "" {
				x.Label = "Valor pago R$"
			}
			p.facts(x.Label, x.Value)
		}
	} else {
		pairs := []string{"Produtos", optional(d.ProductsAmount), "Descontos", optional(d.DiscountAmount), "Valor total", optionalMoney(d.TotalAmount)}
		for _, x := range d.Payments {
			pairs = append(pairs, label(paymentLabels, x.MethodCode), money(x.Amount))
		}
		p.facts(append(pairs, "Troco", optional(d.ChangeAmount), "Tributos aproximados", optional(d.ApproxTaxesAmount))...)
	}
	if d.Receipt != nil {
		for _, s := range d.Receipt.Sections {
			p.heading(s.Title)
			for _, l := range s.Lines {
				p.rich(pageMargin+1, contentWidth-1, 5, p.room, quiet, spans(s.Title, l))
			}
		}
	}

	p.heading("Autenticidade")
	authorized := str(d.AuthorizationProtocol)
	if authorized != "" && d.AuthorizedAt != nil {
		authorized += ", em " + d.AuthorizedAt.In(manaus).Format("02/01/2006 às 15:04")
	}
	manual := make([]string, len(d.ManualFields))
	for i, f := range d.ManualFields {
		manual[i] = fieldLabel(f)
	}
	p.facts("Chave de acesso", formatKey(d.AccessKey), "Situação fiscal", label(fiscalLabels, fiscalLabel(d.Summary)), "Protocolo", authorized,
		"Origem dos dados", label(sourceLabels, d.DataSource), "Digitado por pessoas", strings.Join(manual, ", "), "Revisada por", str(d.ReviewedByName), "Observações", str(d.Notes))
	return p.bytes()
}

package accounting

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"codeberg.org/go-pdf/fpdf"

	"notax/api/internal/core/decimal"
)

const maxPDFIssuers = 200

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

func formatCompetence(c string) string { return c[5:] + "/" + c[:4] }

// summaryPDF resume o pacote para leitura humana; os dados completos ficam nos CSV.
func summaryPDF(m manifest) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("") // cp1252, suficiente para o português
	pdf.SetTitle("Resumo de compras "+formatCompetence(m.Competence), true)
	pdf.SetCreator("NotaX", true)
	pdf.SetCreationDate(m.GeneratedAt)
	pdf.SetModificationDate(m.GeneratedAt)
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 20)
	pdf.AliasNbPages("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(90, 105, 99)
		pdf.CellFormat(0, 5, tr(fmt.Sprintf("Pacote %s, versão %d. Página %d de {nb}", m.PackageID, m.Version, pdf.PageNo())), "", 0, "L", false, 0, "")
	})
	pdf.AddPage()

	text := func(style string, size, height float64, s string) {
		pdf.SetFont("Helvetica", style, size)
		pdf.MultiCell(0, height, tr(s), "", "L", false)
	}
	heading := func(s string) {
		pdf.Ln(5)
		pdf.SetTextColor(11, 107, 80)
		text("B", 12, 7, s)
		pdf.SetTextColor(23, 33, 29)
	}
	pdf.SetDrawColor(207, 216, 211)
	pdf.SetTextColor(23, 33, 29)
	row := func(bold bool, widths []float64, cells ...string) {
		style := ""
		if bold {
			style = "B"
		}
		pdf.SetFont("Helvetica", style, 9.5)
		for i, c := range cells {
			align := "R"
			if i == 0 {
				align = "L"
			}
			c = tr(c)
			for pdf.GetStringWidth(c) > widths[i]-2 && len(c) > 1 {
				c = c[:len(c)-1] // cp1252: um byte por caractere
			}
			pdf.CellFormat(widths[i], 7, c, "B", 0, align, false, 0, "")
		}
		pdf.Ln(-1)
	}

	s := m.Summary
	text("B", 18, 9, "Resumo de compras "+formatCompetence(m.Competence))
	text("", 10.5, 6, m.Workspace.Name)
	text("", 9.5, 5.5, fmt.Sprintf("Versão %d, gerada por %s em %s (horário de Manaus).", m.Version, m.GeneratedBy, m.GeneratedAt.In(manaus).Format("02/01/2006 às 15:04")))

	heading("Totais")
	two := []float64{124, 50}
	row(false, two, "Total de compras das notas com valor informado", money(s.TotalAmount))
	row(false, two, "Notas", strconv.Itoa(s.DocumentCount))
	row(false, two, "Notas com XML", strconv.Itoa(s.CompleteCount))
	row(false, two, "Notas revisadas", strconv.Itoa(s.ReviewedCount))
	row(false, two, "Notas sem valor informado, fora do total", strconv.Itoa(s.WithoutTotalCount))
	row(false, two, "Itens", strconv.Itoa(s.ItemCount))

	if len(s.Pending) > 0 {
		heading("Pendências")
		text("", 9.5, 5.5, "Uma nota pode ter mais de uma pendência. A lista completa está em pendencias.csv.")
		for _, p := range s.Pending {
			row(false, two, label(pendingLabels, p.Code), strconv.Itoa(p.DocumentCount))
		}
	}
	if len(s.Taxes) > 0 {
		heading("Tributos declarados nas notas")
		text("", 9.5, 5.5, "Somas dos valores declarados nos XML. Não são créditos recuperáveis: qualquer aproveitamento depende de análise contábil.")
		for _, t := range s.Taxes {
			row(false, two, label(taxLabels, t.Tax), money(t.Amount))
		}
	}
	heading("Emitentes")
	four := []float64{78, 44, 16, 36}
	row(true, four, "Emitente", "CNPJ/CPF", "Notas", "Total")
	for i, x := range s.Issuers {
		if i == maxPDFIssuers {
			text("", 9.5, 6, fmt.Sprintf("Mais %d emitentes em compras.csv.", len(s.Issuers)-i))
			break
		}
		name := str(x.Name)
		if name == "" {
			name = "Não informado"
		}
		row(false, four, name, taxID(x.TaxID), strconv.Itoa(x.DocumentCount), money(x.TotalAmount))
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("gerar resumo.pdf: %w", err)
	}
	return out.Bytes(), nil
}

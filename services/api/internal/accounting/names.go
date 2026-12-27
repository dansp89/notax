package accounting

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"notax/api/internal/documents"
)

// Pastas do pacote, numeradas para abrir na ordem de leitura.
const (
	notesFolder  = "01_Notas_Fiscais/"
	sefazFolder  = "Layout_SEFAZ/" // as mesmas notas, no outro desenho
	xmlFolder    = "02_XML_Originais/"
	sheetsFolder = "03_Planilhas/"
)

// slug gera um nome seguro para arquivos em qualquer sistema: sem acentos,
// barras ou os símbolos que o Windows recusa.
func slug(s string, limit int) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(s) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		case !unicode.Is(unicode.Mn, r): // acento separado da letra
			dash = true
		}
		if b.Len() >= limit {
			break
		}
	}
	return b.String()
}

func workspaceSlug(name string) string {
	if s := slug(name, 60); s != "" {
		return s
	}
	return "Workspace"
}

// packageName segue o padrão workspace, mês, data e hora do fechamento.
func packageName(workspace, competence string, at time.Time) string {
	return workspaceSlug(workspace) + "_" + competence + "_" + at.In(manaus).Format("2006-01-02_15h04m05") + ".zip"
}

func summaryName(competence string) string { return "00_Resumo_" + competence + ".pdf" }

func modelName(model string) string {
	if model == "55" {
		return "NF-e"
	}
	return "NFC-e"
}

// NoteName identifica a nota sem abri-la: data, tipo, número, loja e valor. O que
// foge do normal vai no fim do nome.
func NoteName(d documents.Summary) string {
	parts := []string{d.Competence + "-sem-data", strings.ReplaceAll(modelName(d.Model), "-", "") + "-" + integer(d.Number)}
	if d.IssueDate != nil {
		parts[0] = *d.IssueDate
	}
	issuer := slug(str(d.IssuerName), 40)
	if issuer == "" {
		issuer = "Emitente-" + str(d.IssuerTaxID)
	}
	parts = append(parts, issuer)
	if d.TotalAmount != nil {
		parts = append(parts, "BRL-"+strings.TrimPrefix(money(*d.TotalAmount), "R$ "))
	} else {
		parts = append(parts, "sem-valor")
	}
	switch {
	case d.FiscalStatus == documents.FiscalCancelled:
		parts = append(parts, "CANCELADA")
	case d.DataSource == documents.SourceSEFAZ:
		parts = append(parts, "consulta-SEFAZ")
	case d.DataSource != documents.SourceXML:
		parts = append(parts, "incompleta")
	}
	return strings.Join(parts, "_")
}

// unique evita dois arquivos com o mesmo nome, sem distinguir maiúsculas, como no Windows.
func (b *builder) unique(name string) string {
	if b.names == nil {
		b.names = map[string]bool{}
	}
	out := name
	for n := 2; b.names[strings.ToLower(out)]; n++ {
		out = name + "_" + strconv.Itoa(n)
	}
	b.names[strings.ToLower(out)] = true
	return out
}

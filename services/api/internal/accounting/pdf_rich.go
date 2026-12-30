package accounting

import (
	"regexp"
	"slices"
	"strings"

	"notax/api/internal/documents"
)

// A consulta gravada guarda só o texto; o negrito segue o que a SEFAZ-AM destaca.
var (
	boldLine  = regexp.MustCompile(`^(EMISSÃO |EMITIDA |Ambiente de |Consumidor não identificado)`)
	boldLabel = regexp.MustCompile(`(Número|Série|Emissão|Protocolo de Autorização|Chave de acesso|CNPJ/CPF|CNPJ do Consumidor|CPF do Consumidor|CNPJ|CPF|Nome|Razão Social|Endereço):`)
)

type span struct {
	text string
	bold bool
}

func spans(section, line string) []span {
	if strings.Contains(strings.ToLower(section), "interesse") { // texto livre da loja
		return []span{{line, false}}
	}
	if boldLine.MatchString(line) {
		return []span{{line, true}}
	}
	var out []span
	at := 0
	for _, m := range boldLabel.FindAllStringIndex(line, -1) {
		out = append(out, span{line[at:m[0]], false}, span{line[m[0]:m[1]], true})
		at = m[1]
	}
	out = append(out, span{line[at:], false})
	return slices.DeleteFunc(out, func(s span) bool { return s.text == "" })
}

// rich escreve os trechos, com quebra entre palavras. room garante a altura da linha, e
// look escolhe a fonte de cada trecho.
func (p *page) rich(left, width, height float64, room func(float64), look func(span) (style string, size float64, c rgb), parts []span) {
	room(height)
	x, y := left, p.GetY()
	for _, s := range parts {
		style, size, c := look(s)
		for _, word := range strings.SplitAfter(s.text, " ") {
			// Um trecho maior que a linha é cortado em pedaços.
			for rest := p.tr(word); rest != ""; {
				p.font(style, size, c)
				if visible := strings.TrimRight(rest, " "); x > left && p.fitting(visible, left+width-x) < len(visible) {
					p.SetY(y + height)
					room(height)
					x, y = left, p.GetY()
					p.font(style, size, c) // a troca de página muda a fonte
				}
				n := len(rest)
				if visible := strings.TrimRight(rest, " "); p.fitting(visible, width) < len(visible) {
					n = max(p.fitting(visible, width), 1)
				}
				p.Text(x, y+height*0.5+size*0.12, rest[:n])
				x += p.GetStringWidth(rest[:n])
				rest = rest[n:]
			}
		}
	}
	p.SetXY(pageMargin, y+height)
}

// quiet é o destaque do layout NotaX: o rótulo recua, em cinza, e o dado fica em preto.
func quiet(s span) (string, float64, rgb) {
	if s.bold && strings.HasSuffix(s.text, ":") {
		return "", 9, muted
	}
	return "", 9, ink
}

// withChange mantém a linha do troco. A página da SEFAZ mostra "NaN" quando a loja
// não o informa, e essa linha não é gravada.
func withChange(totals []documents.ReceiptLine) []documents.ReceiptLine {
	starts := func(prefix string) int {
		return slices.IndexFunc(totals, func(x documents.ReceiptLine) bool { return strings.HasPrefix(strings.ToLower(x.Label), prefix) })
	}
	if starts("forma de pagamento") < 0 || starts("troco") >= 0 {
		return totals
	}
	at := starts("informação dos tributos")
	if at < 0 {
		at = len(totals)
	}
	return slices.Insert(slices.Clone(totals), at, documents.ReceiptLine{Label: "Troco", Value: "Não informado"})
}

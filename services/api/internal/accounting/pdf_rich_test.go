package accounting

import (
	"testing"

	"notax/api/internal/documents"
)

func TestSpans(t *testing.T) {
	bold := func(section, line string) (out string) {
		for _, s := range spans(section, line) {
			if s.bold {
				out += "[" + s.text + "]"
			} else {
				out += s.text
			}
		}
		return out
	}
	for line, want := range map[string]string{
		"EMISSÃO NORMAL": "[EMISSÃO NORMAL]",
		"Número: 12 Série: 3 Emissão: 01/12/2026 17:22:27 - Via Consumidor":  "[Número:] 12 [Série:] 3 [Emissão:] 01/12/2026 17:22:27 - Via Consumidor",
		"Consulte pela Chave de Acesso em www.sefaz.am.gov.br/nfce/consulta": "Consulte pela Chave de Acesso em www.sefaz.am.gov.br/nfce/consulta",
		"Consumidor não identificado":                                        "[Consumidor não identificado]",
	} {
		if got := bold("Informações gerais da Nota", line); got != want {
			t.Errorf("%q", got)
		}
	}
	if got := bold("Informações de interesse do contribuinte", "Número: 1"); got != "Número: 1" {
		t.Errorf("%q", got)
	}
}

func TestWithChange(t *testing.T) {
	in := []documents.ReceiptLine{{Label: "Forma de pagamento", Value: "Valor pago R$"}, {Label: "Cartão de Crédito", Value: "1,00"}, {Label: "Informação dos Tributos Totais", Value: "0,10"}}
	out := withChange(in)
	if len(in) != 3 || len(out) != 4 || out[2].Label != "Troco" || out[2].Value != "Não informado" {
		t.Errorf("%v", out)
	}
	if again := withChange(out); len(again) != 4 {
		t.Errorf("%v", again)
	}
}

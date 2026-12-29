package uf

import (
	"errors"
	"os"
	"strings"
	"testing"

	"notax/api/internal/documents"
	"notax/api/internal/modules/nfce/domain"
)

// Chave fictícia: CNPJ 11.222.333/0001-81, série 1, número 7, 12/2026.
const testKey = "13261211222333000181650010000000071123456785"

func page(t *testing.T, replace ...string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/amazonas.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for i := 0; i < len(replace); i += 2 {
		if !strings.Contains(s, replace[i]) {
			t.Fatalf("trecho ausente: %s", replace[i])
		}
		s = strings.Replace(s, replace[i], replace[i+1], 1)
	}
	return []byte(strings.NewReplacer("{{CHAVE}}", testKey, "{{NUMERO}}", "7").Replace(s))
}

func TestParsePage(t *testing.T) {
	id, c, err := amazonas{}.ParsePage(page(t), testKey)
	if err != nil {
		t.Fatal(err)
	}
	if *id.Total != "1221.78" || *id.IssueDate != "2026-12-17" || id.Competence != "2026-12" || id.Source != documents.SourceSEFAZ {
		t.Errorf("%+v", id)
	}
	if c.IssueTime == nil || *c.IssueTime != "11:55:38" || c.IssuedAt != nil {
		t.Errorf("hora: %v", c.IssueTime)
	}
	p := c.Parties[0]
	if len(c.Parties) != 1 || *p.Name != "MERCADO FICTICIO & FILHOS LTDA" || *p.City != "MANAUS" || *p.UF != "AM" || *p.TaxIDType != "cnpj" {
		t.Errorf("%+v", c.Parties)
	}
	if len(c.Items) != 2 {
		t.Fatalf("%+v", c.Items)
	}
	a, b := c.Items[0], c.Items[1]
	if a.Description != "FARINHA KG" || a.Code != "2984" || a.Unit != "KG" || a.Quantity != "2.28" || a.UnitPrice != "9.9912280702" || a.GrossAmount != "22.78" {
		t.Errorf("%+v", a)
	}
	if b.Position != 2 || b.Description != "CAFÉ 250G" || b.Code != "60 A" || b.GrossAmount != "1199.00" {
		t.Errorf("%+v", b)
	}
	if *c.ApproxTaxes != "62.28" || c.Authorization == nil || c.Authorization.Protocol != "113260000000001" || len(c.Warnings) != 0 {
		t.Errorf("%+v", c)
	}
	r := c.Receipt
	if r.Address != "RUA DE TESTE, 10, NAO INFORMADO, CENTRO, MANAUS, AM" || len(r.Totals) != 5 || r.Totals[2] != (documents.ReceiptLine{Label: "Forma de pagamento", Value: "Valor pago R$"}) || r.Totals[3] != (documents.ReceiptLine{Value: "1.221,78"}) {
		t.Errorf("%+v", r)
	}
	if len(r.Sections) != 3 || len(r.Sections[0].Lines) != 4 || r.Sections[0].Lines[1] != "Número: 7 Série: 1 Emissão: 17/12/2026 11:55:38 - Via Consumidor" || r.Sections[2].Lines[0] != "CPF do Consumidor: 000.000.001-91" {
		t.Errorf("%+v", r.Sections)
	}
	if c.IssuedAt != nil || c.Authorization.At != nil || c.Products != nil || c.Change != nil || len(c.Payments) != 0 {
		t.Errorf("o que a página não informa deve ficar vazio: %+v", c)
	}
}

func TestParsePageRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		page []byte
		want error
	}{
		"outra página":        {[]byte("<html><body>Nota não encontrada</body></html>"), ErrUnexpectedPage},
		"vazia":               {nil, ErrUnexpectedPage},
		"item a menos":        {page(t, `<span class="totalNumb">2</span>`, `<span class="totalNumb">3</span>`), ErrUnexpectedPage},
		"item sem valor":      {page(t, `<span class="valor">22,78</span>`, ``), ErrUnexpectedPage},
		"quantidade ilegível": {page(t, "2,28", "2.28"), ErrUnexpectedPage},
		"sem total":           {page(t, "Valor a pagar", "Outro valor"), ErrUnexpectedPage},
		"outra chave":         {page(t, "{{CHAVE}}", strings.Repeat("1", 44)), ErrPageMismatch},
		"outro CNPJ":          {page(t, "11.222.333/0001-81", "11.222.333/0002-62"), ErrPageMismatch},
		"outro número":        {page(t, "{{NUMERO}}", "8"), ErrPageMismatch},
		"outro mês":           {page(t, "17/12/2026", "17/11/2026"), ErrPageMismatch},
		"homologação":         {page(t, "Ambiente de Produ&ccedil;&atilde;o", "Ambiente de Homologa&ccedil;&atilde;o"), ErrPageMismatch},
	} {
		if _, _, err := (amazonas{}).ParsePage(tc.page, testKey); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParsePageNotices(t *testing.T) {
	for name, p := range map[string][]byte{
		"aviso":     page(t, `<div id="avisos"></div>`, `<div id="avisos">Texto qualquer</div>`),
		"cancelada": page(t, "EMISS&Atilde;O NORMAL", "NOTA CANCELADA"),
	} {
		_, c, err := amazonas{}.ParsePage(p, testKey)
		if err != nil || c.Authorization != nil || len(c.Warnings) != 1 || c.Warnings[0] != documents.WarningNotice {
			t.Errorf("%s: %+v %v", name, c.Warnings, err)
		}
	}
	discount := `<div id="linhaTotal"><label>Descontos R$:</label><span>21,78</span></div><div class="linhaShade" id="linhaTotal"><label>Valor a pagar R$:</label><span class="totalNumb txtMax">1.200,00</span>`
	_, c, err := amazonas{}.ParsePage(page(t, `<div class="linhaShade" id="linhaTotal"><label>Valor a pagar R$:</label><span class="totalNumb txtMax">1.221,78</span>`, discount), testKey)
	if err != nil || len(c.Warnings) != 0 || *c.Discount != "21.78" {
		t.Errorf("desconto: %+v %v", c, err)
	}
	_, c, err = amazonas{}.ParsePage(page(t, `txtMax">1.221,78`, `txtMax">1.221,79`), testKey)
	if err != nil || len(c.Warnings) != 1 || c.Warnings[0] != documents.WarningItemsTotal {
		t.Errorf("soma: %+v %v", c.Warnings, err)
	}
}

// Conferência opcional com uma página real, que não faz parte do repositório.
func TestParseRealPage(t *testing.T) {
	file, key := os.Getenv("NOTAX_TEST_PAGE"), os.Getenv("NOTAX_TEST_PAGE_KEY")
	if file == "" {
		t.Skip("defina NOTAX_TEST_PAGE e NOTAX_TEST_PAGE_KEY")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	id, c, err := amazonas{}.ParsePage(raw, domain.AccessKey(key))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s, %s, %d itens, total %s, avisos %v", *c.Parties[0].Name, *id.IssueDate, len(c.Items), *id.Total, c.Warnings)
	for _, i := range c.Items {
		t.Logf("%d %s | %s | %s %s x %s = %s", i.Position, i.Code, i.Description, i.Quantity, i.Unit, i.UnitPrice, i.GrossAmount)
	}
}

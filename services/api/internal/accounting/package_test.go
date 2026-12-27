package accounting

import (
	"bytes"
	"hash/maphash"
	"os"
	"strings"
	"testing"
	"time"

	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/storage"
)

func TestFormatting(t *testing.T) {
	for in, want := range map[string]string{"0.00": "R$ 0,00", "3.3": "R$ 3,30", "999.99": "R$ 999,99", "1000.00": "R$ 1.000,00", "1234567.89": "R$ 1.234.567,89"} {
		if got := money(decimal.Decimal(in)); got != want {
			t.Errorf("money(%s) = %s", in, got)
		}
	}
	k := strings.Repeat("1234", 11)
	if got := formatKey(&k); got != strings.TrimSpace(strings.Repeat("1234 ", 11)) {
		t.Error(got)
	}
	cnpj, cpf := "11222333000181", "12345678909"
	if taxID(&cnpj) != "11.222.333/0001-81" || taxID(&cpf) != "123.456.789-09" || taxID(nil) != "" {
		t.Error("CNPJ ou CPF mal formatado")
	}
}

func TestCSVCells(t *testing.T) {
	for in, want := range map[string]string{"": "", "Arroz": "Arroz", "=1+1": "'=1+1", "+1": "'+1", "-1": "'-1", "@x": "'@x", "\t=1": "'\t=1", "\r=1": "'\r=1", "a=1": "a=1"} {
		if got := safeCell(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	files, err := storage.OpenLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	b := &builder{ctx: t.Context(), files: files}
	defer b.close()
	out, err := b.spool()
	if err != nil {
		t.Fatal(err)
	}
	tb := newTable(out, "A", "B")
	tb.row("x;y", `z"w`)
	var got bytes.Buffer
	if err := tb.copyTo(&got); err != nil || got.String() != "\ufeffA;B\r\n\"x;y\";\"z\"\"w\"\r\n" {
		t.Errorf("%q %v", got.String(), err)
	}
}

func TestSummaryPDFManyIssuers(t *testing.T) {
	m := manifest{PackageID: identity.New(), Version: 1, Competence: "2026-12", GeneratedAt: time.Now(), GeneratedBy: "Ção 😀",
		Workspace: manifestWorkspace{Name: strings.Repeat("Família ", 40)}, Summary: Summary{TotalAmount: "1.00"}}
	name := strings.Repeat("Açaí ", 50)
	for range maxPDFIssuers + 5 {
		m.Summary.Issuers = append(m.Summary.Issuers, Issuer{Name: &name, TotalAmount: "1.00"})
	}
	out, err := summaryPDF(m, nil)
	if err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) || !bytes.Contains(out, []byte("%%EOF")) {
		t.Errorf("%d bytes, %v", len(out), err)
	}
}

func TestNames(t *testing.T) {
	at := time.Date(2026, 12, 27, 1, 2, 3, 0, time.UTC)
	for in, want := range map[string]string{"Família São João": "Familia-Sao-Joao", "../a\\b:*?\"<>|.": "a-b", "😀": "Workspace", "": "Workspace"} {
		if got := packageName(in, "2026-12", at); got != want+"_2026-12_2026-12-26_21h02m03.zip" {
			t.Errorf("%q: %s", in, got)
		}
	}
	b := &builder{seed: maphash.MakeSeed(), names: map[uint64]struct{}{}}
	if b.unique("a") != "a" || b.unique("A") != "A_2" || b.unique("a") != "a_3" {
		t.Error("nomes repetidos")
	}
}

func sampleNote(items int) documents.Detail {
	ptr := func(s string) *string { return &s }
	dec := func(s string) *decimal.Decimal { d := decimal.Decimal(s); return &d }
	number, at := 122996, time.Date(2026, 9, 12, 21, 34, 0, 0, time.UTC)
	d := documents.Detail{Summary: documents.Summary{Model: "65", Number: &number, Series: &number, AccessKey: ptr(strings.Repeat("1234", 11)), Competence: "2026-09",
		IssueDate: ptr("2026-09-12"), IssuerName: ptr("Mercadinho Fictício"), IssuerTaxID: ptr("11222333000181"), TotalAmount: dec("1614.41"), DataSource: "xml",
		FiscalStatus: "authorized"}, IssuedAt: &at, ProductsAmount: dec("1620.00"), DiscountAmount: dec("5.59"), ApproxTaxesAmount: dec("212.30"), ChangeAmount: dec("0.00"),
		AuthorizationProtocol: ptr("113260000000001"), AuthorizedAt: &at, Payments: []documents.Payment{{Position: 1, MethodCode: "17", Amount: "1614.41"}},
		Parties: []documents.Party{{Role: "issuer", Name: ptr("MERCADINHO FICTICIO LTDA"), City: ptr("Manaus"), UF: ptr("AM")}}}
	for i := range items {
		d.Items = append(d.Items, documents.Item{Position: i + 1, Code: "7898371002609", Description: strings.Repeat("COPO DESCARTÁVEL 250ML ", 1+i%4), Unit: "UN", Quantity: "2.2500", UnitPrice: "12.4900000000", GrossAmount: "28.10", DiscountAmount: dec("0.10")})
	}
	return d
}

func TestNotePDF(t *testing.T) {
	options := defaultPDFOptions()
	options.workspace = "Restaurante Fictício"
	side := options.side(sampleNote(1))(2)
	if len(side) != 2 || side[0] != "Restaurante Fictício  ·  NFC-e nº 122996, série 122996  ·  Mercadinho Fictício  ·  11.222.333/0001-81  ·  12/09/2026  ·  R$ 1.614,41" || !strings.HasSuffix(side[1], "Folha 2 de {nb}") {
		t.Errorf("%q", side)
	}
	off := PDFOptions{}
	if off.footer("padrão") != "" || off.side(sampleNote(1)) != nil || options.footer("padrão") != "padrão" {
		t.Error("opções desligadas")
	}
	if _, err := NotePDF(sampleNote(1), off, time.Now()); err != nil {
		t.Error(err)
	}
	for _, d := range []documents.Detail{sampleNote(60), sampleNote(0), {Summary: documents.Summary{Model: "65", Competence: "2026-09"}}} {
		out, err := NotePDF(d, options, time.Now())
		if err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) {
			t.Fatal(err)
		}
	}
	for _, d := range []documents.Detail{sampleNote(150), sampleNote(1)} {
		if out, err := SEFAZPDF(d, options, time.Now()); err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) {
			t.Fatal(err)
		}
	}
	if quantity("2.0000") != "2" || quantity("0.3330") != "0,333" || unitPrice("10.0000000000") != "10,00" || unitPrice("3.4567000000") != "3,4567" {
		t.Error("números")
	}
	// Amostras para conferência visual.
	if dir := os.Getenv("NOTAX_PDF_SAMPLES"); dir != "" {
		a := sampleNote(60)
		c := sampleNote(3)
		c.FiscalStatus = "cancelled"
		m := manifest{PackageID: identity.New(), Version: 1, Competence: "2026-09", GeneratedAt: time.Now(), GeneratedBy: "Pessoa Teste", Workspace: manifestWorkspace{Name: "Restaurante Fictício"},
			Summary: Summary{TotalAmount: "1614.41", DocumentCount: 2, CompleteCount: 2, ItemCount: 63, Issuers: []Issuer{{Name: a.IssuerName, TaxID: a.IssuerTaxID, DocumentCount: 2, TotalAmount: "1614.41"}},
				Taxes: []TaxTotal{{"ICMS", "120.00"}}, Pending: []PendingCount{{PendingCancelled, 1}}}}
		for name, f := range map[string]func() ([]byte, error){"nota": func() ([]byte, error) { return NotePDF(a, options, time.Now()) }, "sefaz": func() ([]byte, error) { return SEFAZPDF(a, options, time.Now()) }, "cancelada": func() ([]byte, error) { return NotePDF(c, options, time.Now()) },
			"resumo": func() ([]byte, error) { return summaryPDF(m, []documents.Summary{a.Summary, c.Summary}) }} {
			out, err := f()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dir+"/"+name+".pdf", out, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Notas gravadas antes do limite na importação podem ter textos enormes.
func TestPDFWithHugeTexts(t *testing.T) {
	huge := strings.Repeat("a", 2<<20)
	d := sampleNote(1)
	d.IssuerName = &huge
	d.Items[0].Code, d.Items[0].Unit = huge, huge
	start := time.Now()
	for _, f := range []func(documents.Detail, PDFOptions, time.Time) ([]byte, error){NotePDF, SEFAZPDF} {
		if _, err := f(d, PDFOptions{}, time.Now()); err != nil {
			t.Error(err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("levou %s", took)
	}
}

func TestFitKeepsWhatFits(t *testing.T) {
	p := newPage("a", "b", nil, time.Now())
	p.font("", 8, ink)
	for _, s := range []string{"", "i", "Mercado Fictício", strings.Repeat("W", 200), strings.Repeat("ação ", 50)} {
		for _, width := range []float64{1, 10, 33.3, 115} {
			want := p.tr(s)
			for p.GetStringWidth(want) > width-2 && len(want) > 1 {
				want = want[:len(want)-1]
			}
			if got := p.fit(s, width); got != want {
				t.Errorf("%q em %v: %q, esperado %q", s, width, got, want)
			}
		}
	}
}

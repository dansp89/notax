package accounting

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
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
	tb := newTable("A", "B")
	tb.row("x;y", `z"w`)
	got, err := tb.bytes()
	if err != nil || string(got) != "\ufeffA;B\r\n\"x;y\";\"z\"\"w\"\r\n" {
		t.Errorf("%q %v", got, err)
	}
}

func TestSummaryPDFManyIssuers(t *testing.T) {
	m := manifest{PackageID: identity.New(), Version: 1, Competence: "2026-12", GeneratedAt: time.Now(), GeneratedBy: "Ção 😀",
		Workspace: manifestWorkspace{Name: strings.Repeat("Família ", 40)}, Summary: Summary{TotalAmount: "1.00"}}
	name := strings.Repeat("Açaí ", 50)
	for range maxPDFIssuers + 5 {
		m.Summary.Issuers = append(m.Summary.Issuers, Issuer{Name: &name, TotalAmount: "1.00"})
	}
	out, err := summaryPDF(m)
	if err != nil || !bytes.HasPrefix(out, []byte("%PDF-")) || !bytes.Contains(out, []byte("%%EOF")) {
		t.Errorf("%d bytes, %v", len(out), err)
	}
}

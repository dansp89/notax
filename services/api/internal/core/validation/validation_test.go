package validation

import (
	"strings"
	"testing"
)

func TestEmail(t *testing.T) {
	e := Errors{}
	if got := e.Email("email", "  Ana@Exemplo.com "); got != "ana@exemplo.com" || len(e) > 0 {
		t.Fatalf("got %q, %v", got, e)
	}
	for _, s := range []string{"ana@exemplo", "", "ana", "Ana <ana@exemplo.com>", "a@b.com\r\nBcc: c@d.com", "a@b.com, c@d.com"} {
		e := Errors{}
		if e.Email("email", s); len(e) == 0 {
			t.Errorf("%q deveria ser inválido", s)
		}
	}
}

func TestNameAndPassword(t *testing.T) {
	for _, s := range []string{" ", "a\x00b", strings.Repeat("a", 121)} {
		e := Errors{}
		if e.Name("name", s); len(e) == 0 {
			t.Errorf("nome %q deveria ser inválido", s)
		}
	}
	for s, ok := range map[string]bool{"curta": false, "dez-letras": true, strings.Repeat("a", 257): false} {
		e := Errors{}
		if e.Password("password", s); (len(e) == 0) != ok {
			t.Errorf("senha de %d caracteres: ok=%v", len(s), !ok)
		}
	}
}

package authentication

import (
	"context"
	"strings"
	"testing"
)

func TestPassword(t *testing.T) {
	ctx := context.Background()
	h, err := hashPassword(ctx, "correta-e-longa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Fatalf("formato inesperado: %s", h)
	}
	for pw, want := range map[string]bool{"correta-e-longa": true, "errada": false, "": false} {
		if ok, err := verifyPassword(ctx, pw, h); err != nil || ok != want {
			t.Errorf("verify(%q) = %v, %v", pw, ok, err)
		}
	}
	for _, bad := range []string{"", "texto", "$argon2id$v=19$m=1,t=0,p=1$AA$AA", "$argon2i$v=19$m=1,t=1,p=1$AA$AA"} {
		if ok, err := verifyPassword(ctx, "x", bad); err == nil || ok {
			t.Errorf("hash %q deveria ser recusado", bad)
		}
	}
}

func TestInitialWorkspaceName(t *testing.T) {
	for name, want := range map[string]string{
		"Ana Souza": "Notas de Ana", strings.Repeat("é", 120): "Notas de " + strings.Repeat("é", 60),
	} {
		if got := initialWorkspaceName(name); got != want {
			t.Errorf("%q: %q", name, got)
		}
	}
}

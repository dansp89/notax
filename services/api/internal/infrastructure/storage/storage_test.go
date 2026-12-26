package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocal(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Put(ctx, "ws/a.xml", strings.NewReader("um")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "ws/a.xml", strings.NewReader("dois")); !errors.Is(err, os.ErrExist) {
		t.Errorf("sobrescrita deveria falhar: %v", err)
	}
	f, err := s.Open(ctx, "ws/a.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "um" {
		t.Errorf("conteúdo: %s", b)
	}
	if err := os.Symlink(os.TempDir(), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../fora.xml", "/etc/fora.xml", "link/fora.xml", "ws/../../fora.xml"} {
		if err := s.Put(ctx, key, strings.NewReader("x")); err == nil {
			t.Errorf("%s escapou do diretório", key)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "ws"))
	if len(entries) != 1 {
		t.Errorf("sobraram arquivos temporários: %v", entries)
	}
}

package authentication

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"notax/api/internal/core/apperr"
)

func TestFetchGravatar(t *testing.T) {
	status, path := http.StatusOK, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.String()
		w.WriteHeader(status)
		_, _ = w.Write([]byte("foto"))
	}))
	defer srv.Close()
	raw, err := fetchGravatar(context.Background(), srv.URL+"/", " Test@Example.com ")
	// SHA-256 de test@example.com: o e-mail nunca sai em texto.
	if err != nil || string(raw) != "foto" || path != "/973dfe463ec85785f5f95af5ba3906eedb2d931c24e69824a89ea65dba4e813b?s=512&r=g&d=404" {
		t.Errorf("%s %q %v", raw, path, err)
	}
	for code, want := range map[int]string{404: "GRAVATAR_NOT_FOUND", 302: "GRAVATAR_UNAVAILABLE", 500: "GRAVATAR_UNAVAILABLE"} {
		status = code
		var e *apperr.Error
		if _, err := fetchGravatar(context.Background(), srv.URL+"/", "a@exemplo.com"); !errors.As(err, &e) || e.Code != want {
			t.Errorf("%d: %v", code, err)
		}
	}
}

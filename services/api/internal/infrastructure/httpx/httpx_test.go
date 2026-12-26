package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"

	"notax/api/internal/core/identity"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:1234"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.7")
	if ip := clientIP(r, false); ip != "10.0.0.9" {
		t.Errorf("sem proxy confiável: %s", ip)
	}
	if ip := clientIP(r, true); ip != "203.0.113.7" {
		t.Errorf("com proxy: %s", ip)
	}
	r.Header.Set("X-Forwarded-For", "lixo")
	if ip := clientIP(r, true); ip != "10.0.0.9" {
		t.Errorf("cabeçalho inválido: %s", ip)
	}
}

func TestDecodeJSON(t *testing.T) {
	for body, ok := range map[string]bool{
		`{"a":"x"}`: true, `{"a":"x","b":1}`: false, `{"a":"x"}{}`: false, ``: false,
		`{"a":"` + strings.Repeat("x", maxBody) + `"}`: false,
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		var v struct{ A string }
		if err := DecodeJSON(httptest.NewRecorder(), r, &v); (err == nil) != ok {
			t.Errorf("corpo de %d bytes: err=%v", len(body), err)
		}
	}
}

func TestNewList(t *testing.T) {
	id := func(i identity.ID) identity.ID { return i }
	l := NewList([]identity.ID{"a", "b", "c"}, Page{Limit: 2}, id)
	if len(l.Items) != 2 || l.NextCursor == nil || *l.NextCursor != "b" {
		t.Errorf("%+v", l)
	}
	if l := NewList(nil, Page{Limit: 2}, id); l.Items == nil || l.NextCursor != nil {
		t.Errorf("%+v", l)
	}
}

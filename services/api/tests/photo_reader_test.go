package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const sampleKey = "13261111222333000181650010000001231123456782"

// fakeReader faz o papel dos serviços: guarda o pedido e responde no formato de cada um.
type fakeReader struct {
	mu     sync.Mutex
	calls  int
	url    string
	header http.Header
	body   m
	status int // zero: 200
	text   string
}

func (f *fakeReader) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	f.calls++
	f.url, f.header, f.body = r.URL.String(), r.Header, nil
	_ = json.Unmarshal(raw, &f.body)
	rec := httptest.NewRecorder()
	var out any = m{"error": m{"message": "detalhe do serviço"}}
	switch {
	case f.status != 0:
		rec.WriteHeader(f.status)
	case strings.HasSuffix(r.URL.Path, "/messages"):
		out = m{"content": []m{{"type": "thinking", "thinking": ""}, {"type": "text", "text": f.text}}}
	default:
		out = m{"choices": []m{{"message": m{"content": f.text}}}}
	}
	_ = json.NewEncoder(rec).Encode(out)
	return rec.Result(), nil
}

func photoOf(t *testing.T, side int) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, side, 20)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPhotoReader(t *testing.T) {
	e := setupEmpty(t)
	dev := e.develop()
	c := e.register()
	const path, read = "/platform/photo-reader", "/nfce/photo-reader"
	send := func(photo []byte) response {
		return c.send(photo, c.workspace())
	}
	for _, r := range []response{c.do("GET", path, nil), c.do("PUT", path, m{}), c.do("DELETE", path, nil), c.do("POST", path+"/test", m{})} {
		c.expect(403, "FORBIDDEN", r)
	}
	if r := dev.expect(200, "", dev.do("GET", path, nil)); r.body["configured"] != false || len(r.body["presets"].([]any)) != 3 {
		t.Errorf("%v", r.body)
	}
	if r := c.expect(200, "", c.in(c.workspace(), "GET", read, nil)); r.str("name") != "" {
		t.Errorf("%v", r.body)
	}
	c.expect(422, "PHOTO_READER_OFF", send(photoOf(t, 30)))
	dev.expect(422, "PHOTO_READER_OFF", dev.do("POST", path+"/test", m{}))

	in := func(change m) m {
		out := m{"provider": "openai", "url": "https://api.openai.com/v1", "model": "gpt-6-luna", "token": "token-secreto"}
		for k, v := range change {
			out[k] = v
		}
		return out
	}
	for _, bad := range []m{{"provider": "x"}, {"url": "http://api.openai.com/v1"}, {"url": "https://a:b@x.com"}, {"url": "https://x.com/?a=1"}, {"url": ""}, {"model": ""}, {"model": "a b"}, {"token": ""}, {"token": "a\nb"}} {
		dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path, in(bad)))
	}

	// O teste usa o que está na tela, sem gravar, e confere a leitura.
	e.photo.text = "A chave é 1326 1111 2223 3300 0181 6500 1000 0001 2311 2345 6782."
	if r := dev.expect(200, "", dev.do("POST", path+"/test", m{"reader": in(nil)})); r.str("model") != "gpt-6-luna" {
		t.Errorf("%v", r.body)
	}
	if e.photo.url != "https://api.openai.com/v1/chat/completions" || e.photo.header.Get("Authorization") != "Bearer token-secreto" || e.photo.body["reasoning_effort"] != "medium" {
		t.Errorf("%s %v", e.photo.url, e.photo.body["model"])
	}
	if n := e.count(`SELECT count(*) FROM photo_reader`); n != 0 {
		t.Error("o teste gravou")
	}
	e.photo.text = strings.Replace(sampleKey, "123", "124", 1)
	dev.expect(422, "PHOTO_READER_MISREAD", dev.do("POST", path+"/test", m{"reader": in(nil)}))
	for status, want := range map[int]string{401: "token", 402: "crédito", 403: "permissão", 404: "Modelo", 429: "limite", 400: "detalhe do serviço", 503: "fora do ar"} {
		e.photo.status = status
		if r := dev.expect(422, "PHOTO_READER_FAILED", dev.do("POST", path+"/test", m{"reader": in(nil)})); !strings.Contains(r.raw(), want) || strings.Contains(r.raw(), "secreto") {
			t.Errorf("%d: %s", status, r.raw())
		}
	}
	e.photo.status = 0

	// Um só provedor: o segundo substitui o primeiro. A URL completa também serve.
	dev.expect(200, "", dev.do("PUT", path, in(nil)))
	claude := m{"provider": "claude", "url": "https://api.anthropic.com/v1/messages", "model": "claude-haiku-5-5"}
	dev.expect(400, "VALIDATION_FAILED", dev.do("PUT", path, in(m{"url": "https://outro.exemplo.com/v1", "token": ""})))
	dev.expect(400, "VALIDATION_FAILED", dev.do("POST", path+"/test", m{"reader": in(m{"url": "https://outro.exemplo.com/v1", "token": ""})}))
	r := dev.expect(200, "", dev.do("PUT", path, in(claude)))
	if r.str("url") != "https://api.anthropic.com/v1" || strings.Contains(r.raw(), "secreto") {
		t.Errorf("%s", r.raw())
	}
	dev.expect(200, "", dev.do("PUT", path, in(m{"provider": "claude", "url": "https://api.anthropic.com/v1", "model": "claude-sonnet-5-6", "token": ""})))
	var sealed []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT token FROM photo_reader`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte("secreto")) {
		t.Errorf("token em claro: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'photo_reader.changed' AND metadata::text NOT LIKE '%secreto%'`); n != 3 {
		t.Errorf("auditoria: %d", n)
	}

	// A foto da pessoa.
	if r := c.expect(200, "", c.in(c.workspace(), "GET", read, nil)); r.str("name") != "Claude" {
		t.Errorf("%v", r.body)
	}
	e.photo.text = sampleKey
	if r := c.expect(200, "", send(photoOf(t, 30))); r.str("accessKey") != sampleKey {
		t.Errorf("%v", r.body)
	}
	if e.photo.url != "https://api.anthropic.com/v1/messages" || e.photo.header.Get("X-Api-Key") != "token-secreto" || e.photo.header.Get("Anthropic-Version") == "" || e.photo.body["model"] != "claude-sonnet-5-6" {
		t.Errorf("%s %v", e.photo.url, e.photo.body["model"])
	}
	for _, text := range []string{"NADA", "", strings.Replace(sampleKey, "222333", "222334", 1)} {
		e.photo.text = text
		c.expect(422, "KEY_NOT_FOUND", send(photoOf(t, 30)))
	}
	// A primeira resposta não basta: a segunda leva a foto e as partes ampliadas.
	content := e.photo.body["messages"].([]any)[0].(m)["content"].([]any)
	if len(content) != 5 {
		t.Errorf("%d itens na segunda tentativa", len(content))
	}
	// Pontas apagadas e CNPJ mal lido: o resto do cupom completa.
	e.photo.text = "CHAVE: ??26 1111 2228 3300 0181 6500 1000 0001 2311 2345 6782\nCNPJ: 11.222.333/0001-81\nEMISSAO: 21/11/2026\nSERIE: 001\nNUMERO: 000000123"
	if r := c.expect(200, "", send(photoOf(t, 30))); r.str("accessKey") != sampleKey {
		t.Errorf("%v", r.body)
	}
	if r := c.expect(200, "", c.sendTo("?draft=true", photoOf(t, 30), c.workspace())); r.str("accessKey") != sampleKey || !strings.Contains(r.raw(), `"doubts":[0,1,`) {
		t.Errorf("%s", r.raw())
	}
	// Um caractere do código numérico ilegível: só vira rascunho para quem pede.
	e.photo.text = "CHAVE: 1326 1111 2223 3300 0181 6500 1000 0001 2311 2?45 6782"
	c.expect(422, "KEY_NOT_FOUND", send(photoOf(t, 30)))
	if r := c.expect(200, "", c.sendTo("?draft=true", photoOf(t, 30), c.workspace())); r.str("accessKey") != "" || r.str("draft") != "1326111122233300018165001000000123112?456782" || !strings.Contains(r.raw(), `"doubts":[37]`) {
		t.Errorf("%s", r.raw())
	}
	// Um quadro da câmera ao vivo faz um pedido só.
	e.photo.text = "NADA"
	calls := e.photo.calls
	c.expect(422, "KEY_NOT_FOUND", c.sendTo("?live=true", photoOf(t, 30), c.workspace()))
	if e.photo.calls != calls+1 {
		t.Errorf("%d pedidos ao vivo", e.photo.calls-calls)
	}
	calls = e.photo.calls
	c.expect(422, "INVALID_IMAGE", send([]byte("isto não é uma foto")))
	c.expect(422, "INVALID_IMAGE", send(photoOf(t, 2700)))
	c.expect(422, "INVALID_IMAGE", send(make([]byte, 5<<20)))
	other := e.register()
	c.expect(404, "NOT_FOUND", c.send(photoOf(t, 30), other.workspace()))
	if e.photo.calls != calls {
		t.Error("uma foto recusada foi enviada ao serviço")
	}
	e.photo.status = 401
	if r := c.expect(422, "PHOTO_READER_FAILED", send(photoOf(t, 30))); strings.Contains(r.raw(), "token") {
		t.Errorf("motivo interno mostrado: %s", r.raw())
	}
	e.photo.status = 0
	e.exec(`UPDATE system_settings SET value = '1' WHERE key = 'limits.photo_reads_hour'`)
	other.expect(422, "KEY_NOT_FOUND", other.send(photoOf(t, 30), other.workspace()))

	if r := dev.expect(200, "", dev.do("DELETE", path, nil)); r.body["configured"] != false {
		t.Errorf("%v", r.body)
	}
	if n := e.count(`SELECT count(*) FROM photo_reader`); n != 0 {
		t.Error("o token continuou no banco")
	}
}

func (r response) raw() string { b, _ := json.Marshal(r.body); return string(b) }

func (c *client) send(photo []byte, workspace string) response {
	return c.sendTo("", photo, workspace)
}

func (c *client) sendTo(query string, photo []byte, workspace string) response {
	r := httptest.NewRequest("POST", "/api/v1/nfce/photo-reader"+query, bytes.NewReader(photo))
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("X-Workspace-Id", workspace)
	r.Header.Set("Content-Type", "image/jpeg")
	w := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(w, r)
	out := response{status: w.Code, header: w.Header()}
	_ = json.Unmarshal(w.Body.Bytes(), &out.body)
	return out
}

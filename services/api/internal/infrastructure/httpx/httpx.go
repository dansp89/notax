// Package httpx concentra o que é comum à camada HTTP.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
)

type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func Handle(h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

func WriteJSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// O status já foi enviado: falha aqui significa conexão encerrada pelo cliente.
	_ = json.NewEncoder(w).Encode(v)
	return nil
}

func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

var statuses = map[apperr.Kind]int{
	apperr.KindInvalid:          http.StatusBadRequest,
	apperr.KindUnauthenticated:  http.StatusUnauthorized,
	apperr.KindForbidden:        http.StatusForbidden,
	apperr.KindNotFound:         http.StatusNotFound,
	apperr.KindConflict:         http.StatusConflict,
	apperr.KindUnprocessable:    http.StatusUnprocessableEntity,
	apperr.KindRateLimited:      http.StatusTooManyRequests,
	apperr.KindMethodNotAllowed: http.StatusMethodNotAllowed,
}

type errorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID identity.ID       `json:"requestId"`
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	id := Info(r.Context()).RequestID
	status := http.StatusInternalServerError
	body := errorBody{Code: "INTERNAL_ERROR", Message: "Erro interno. Tente novamente.", RequestID: id}
	var e *apperr.Error
	if errors.As(err, &e) {
		status = statuses[e.Kind]
		body.Code, body.Message, body.Fields = e.Code, e.Message, e.Fields
		if e.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(e.RetryAfter.Seconds()))))
		}
	} else if !errors.Is(err, context.Canceled) {
		slog.ErrorContext(r.Context(), "erro interno", "request_id", id, "error", err)
	}
	_ = WriteJSON(w, status, map[string]any{"error": body})
}

const maxBody = 64 << 10

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	invalid := apperr.New(apperr.KindInvalid, "INVALID_JSON", "O corpo da requisição não é um JSON válido.")
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return apperr.New(apperr.KindInvalid, "INVALID_CONTENT_TYPE", "Use Content-Type application/json.")
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalid
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return invalid
	}
	return nil
}

func PathID(r *http.Request, name string) (identity.ID, error) {
	id, err := identity.Parse(r.PathValue(name))
	if err != nil {
		return "", apperr.New(apperr.KindInvalid, "INVALID_ID", "Identificador inválido.")
	}
	return id, nil
}

// Workspace lê o escopo da operação. A autorização é verificada pelo serviço.
func Workspace(r *http.Request) (identity.ID, error) {
	id, err := identity.Parse(r.Header.Get("X-Workspace-Id"))
	if err != nil {
		return "", apperr.New(apperr.KindInvalid, "WORKSPACE_REQUIRED", "Informe o workspace no cabeçalho X-Workspace-Id.")
	}
	return id, nil
}

// Attachment prepara o envio de um arquivo privado como download.
func Attachment(w http.ResponseWriter, name, mediaType string, size int64) {
	h := w.Header()
	h.Set("Content-Type", mediaType)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
}

// ExtendDeadlines amplia os prazos da conexão em operações longas.
func ExtendDeadlines(w http.ResponseWriter, d time.Duration) error {
	rc, t := http.NewResponseController(w), time.Now().Add(d)
	if err := errors.Join(rc.SetReadDeadline(t), rc.SetWriteDeadline(t)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

// Stream envia um arquivo de qualquer tamanho. O prazo vale para cada trecho: um
// download longo continua enquanto o cliente estiver recebendo.
func Stream(w http.ResponseWriter, r io.Reader) {
	const chunk = 1 << 20
	for {
		if err := ExtendDeadlines(w, 2*time.Minute); err != nil {
			return
		}
		if _, err := io.CopyN(w, r, chunk); err != nil { // fim do arquivo ou conexão encerrada pelo cliente
			return
		}
	}
}

// Page é uma paginação por cursor; o cursor é o ULID do último item recebido.
type Page struct {
	Limit  int
	Cursor string
}

func ParsePage(r *http.Request) (Page, error) {
	p := Page{Limit: 50}
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			return p, apperr.Validation(map[string]string{"limit": "Use um valor entre 1 e 100."})
		}
		p.Limit = n
	}
	if v := q.Get("cursor"); v != "" {
		id, err := identity.Parse(v)
		if err != nil {
			return p, apperr.Validation(map[string]string{"cursor": "Cursor inválido."})
		}
		p.Cursor = id.String()
	}
	return p, nil
}

type List[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// NewList espera até Limit+1 itens; o excedente indica que há outra página.
func NewList[T any](items []T, p Page, id func(T) identity.ID) List[T] {
	l := List[T]{Items: items}
	if l.Items == nil {
		l.Items = []T{}
	}
	if len(items) > p.Limit {
		l.Items = items[:p.Limit]
		c := id(l.Items[p.Limit-1]).String()
		l.NextCursor = &c
	}
	return l
}

type RequestInfo struct {
	RequestID identity.ID
	IP        string
	UserAgent string
}

// Network identifica a origem nos limites de uso. Em IPv6, cada assinante recebe pelo
// menos um /64 inteiro: contar endereços isolados não limitaria nada.
func (i RequestInfo) Network() string { return Network(i.IP) }

func Network(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	if addr = addr.Unmap().WithZone(""); addr.Is4() {
		return addr.String()
	}
	p, _ := addr.Prefix(64)
	return p.String()
}

type infoKey struct{}

func Info(ctx context.Context) RequestInfo {
	i, _ := ctx.Value(infoKey{}).(RequestInfo)
	return i
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(s int) {
	if r.status == 0 {
		r.status = s
	}
	r.ResponseWriter.WriteHeader(s)
}

// Unwrap permite que http.ResponseController ajuste os prazos da conexão.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Middleware identifica, registra e protege a requisição contra panics.
// O log não inclui query, corpo nem cabeçalhos.
func Middleware(trustProxy bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ua := strings.ToValidUTF8(strings.ReplaceAll(r.UserAgent(), "\x00", ""), "")
		if rs := []rune(ua); len(rs) > 300 {
			ua = string(rs[:300])
		}
		info := RequestInfo{RequestID: identity.New(), IP: clientIP(r, trustProxy), UserAgent: ua}
		r = r.WithContext(context.WithValue(r.Context(), infoKey{}, info))
		rec := &recorder{ResponseWriter: w}
		h := rec.Header()
		h.Set("X-Request-Id", info.RequestID.String())
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		defer func() {
			if v := recover(); v != nil {
				slog.ErrorContext(r.Context(), "panic", "request_id", info.RequestID, "panic", v)
				if rec.status == 0 {
					WriteError(rec, r, errors.New("panic"))
				}
			}
			slog.InfoContext(r.Context(), "http", "request_id", info.RequestID, "method", r.Method,
				"path", r.URL.Path, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

// clientIP usa o último endereço de X-Forwarded-For, que é o anexado pelo nosso proxy.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}

package app

import (
	"net/http"
	"slices"

	"notax/api/internal/core/apperr"
	"notax/api/internal/infrastructure/httpx"
)

// appOrigins são as origens das telas do aplicativo no Android e no iOS. O
// domínio é reservado (RFC 6761): nenhum site da internet pode usá-lo.
var appOrigins = []string{"https://app.notax.localhost", "capacitor://app.notax.localhost"}

// guardOrigin complementa o SameSite=Strict dos cookies.
//
// O aplicativo pode chamar a API de outra origem, mas só com o token de
// Authorization: a permissão não inclui credenciais, e qualquer cookie que
// chegue junto é ignorado. As demais origens continuam bloqueadas.
func guardOrigin(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Add("Vary", "Origin")
		if slices.Contains(appOrigins, origin) {
			r.Header.Del("Cookie")
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", "Retry-After, X-Request-Id")
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Workspace-Id")
				h.Set("Access-Control-Max-Age", "3600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		// Requisições com Authorization não dependem de cookies e não estão sujeitas a CSRF.
		if r.Header.Get("Authorization") == "" && protection.Check(r) != nil {
			httpx.WriteError(w, r, apperr.New(apperr.KindForbidden, "CROSS_ORIGIN_BLOCKED", "Origem não autorizada."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

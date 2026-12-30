package vision

import (
	"net/http"
	"time"

	"notax/api/internal/modules/nfce/infrastructure/sefaz"
)

// NewHTTPClient só alcança endereços públicos por HTTPS e não segue redirecionamentos,
// que poderiam levar o token e a foto a outro lugar.
func NewHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DialContext: sefaz.PublicDialer().DialContext, TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2: true, IdleConnTimeout: time.Minute, MaxIdleConnsPerHost: 4},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

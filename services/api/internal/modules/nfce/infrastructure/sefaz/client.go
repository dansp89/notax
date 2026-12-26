// Package sefaz acessa as páginas públicas das secretarias de fazenda.
package sefaz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"syscall"
	"time"

	"golang.org/x/net/html/charset"
)

const maxPage = 4 << 20

// Client só acessa os domínios informados, por HTTPS, sem seguir redirecionamentos
// nem guardar cookies.
type Client struct {
	hosts []string
	http  *http.Client
}

func NewClient(hosts ...string) *Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}
	return &Client{hosts: hosts, http: &http.Client{
		Timeout: 25 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second,
			MaxConnsPerHost: 1, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")

// publicOnly roda depois do DNS, com o endereço que será de fato usado.
func publicOnly(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if ip := a.Addr().Unmap(); a.Port() != 443 || !ip.IsGlobalUnicast() || ip.IsPrivate() || carrierNAT.Contains(ip) {
		return errors.New("endereço de rede não permitido")
	}
	return nil
}

// Fetch devolve a página em UTF-8. Os erros não incluem o endereço, que
// identifica a nota.
func (c *Client) Fetch(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || !slices.Contains(c.hosts, u.Host) {
		return nil, errors.New("endereço de consulta não permitido")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("endereço de consulta inválido")
	}
	req.Header.Set("User-Agent", "NotaX")
	req.Header.Set("Accept", "text/html")
	res, err := c.http.Do(req)
	if err != nil {
		var e *url.Error
		if errors.As(err, &e) {
			err = e.Err
		}
		return nil, fmt.Errorf("consultar a SEFAZ: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("a SEFAZ respondeu com status %d", res.StatusCode)
	}
	r, err := charset.NewReader(io.LimitReader(res.Body, maxPage+1), res.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(r)
	if err == nil && len(data) > maxPage {
		err = errors.New("a página da SEFAZ é grande demais")
	}
	return data, err
}

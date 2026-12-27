// Package sefaz acessa as páginas públicas das secretarias de fazenda.
package sefaz

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"notax/api/internal/modules/nfce/domain"
)

const maxPage = 4 << 20

// Client só acessa os domínios informados por HTTPS, sem seguir redirecionamentos.
// Cookies são mantidos apenas nas sessões curtas do formulário com CAPTCHA.
type Client struct {
	hosts    []string
	http     *http.Client
	mu       sync.Mutex
	sessions map[string]formSession
}

type formSession struct {
	jar     http.CookieJar
	action  string
	expires time.Time
}

type Challenge struct {
	SessionID string `json:"sessionId"`
	Image     string `json:"image"`
	MediaType string `json:"mediaType"`
}

func NewClient(hosts ...string) *Client {
	dialer := PublicDialer()
	return &Client{hosts: hosts, sessions: map[string]formSession{}, http: &http.Client{
		Timeout: 25 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second,
			MaxConnsPerHost: 1, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// StartConsultation abre o formulário e conserva os cookies que vinculam o CAPTCHA à sessão.
func (c *Client) StartConsultation(ctx context.Context, formURL string) (Challenge, error) {
	if !c.allowed(formURL) {
		return Challenge{}, errors.New("endereço de consulta não permitido")
	}
	jar, _ := cookiejar.New(nil)
	client := c.withJar(jar)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, formURL, nil)
	if err != nil {
		return Challenge{}, err
	}
	req.Header.Set("User-Agent", "NotaX")
	res, err := client.Do(req)
	if err != nil {
		return Challenge{}, fmt.Errorf("abrir formulário da SEFAZ: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Challenge{}, fmt.Errorf("a SEFAZ respondeu com status %d", res.StatusCode)
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, maxPage+1))
	if err != nil || len(page) > maxPage {
		return Challenge{}, errors.New("formulário da SEFAZ inválido")
	}
	actionPath, imagePath, err := consultFormFields(page)
	if err != nil {
		return Challenge{}, err
	}
	actionURL, err := res.Request.URL.Parse(actionPath)
	if err != nil || !c.allowed(actionURL.String()) {
		return Challenge{}, errors.New("formulário da SEFAZ inválido")
	}
	imageURL, err := res.Request.URL.Parse(imagePath)
	if err != nil || !c.allowed(imageURL.String()) {
		return Challenge{}, errors.New("CAPTCHA da SEFAZ inválido")
	}
	imageReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL.String(), nil)
	if err != nil {
		return Challenge{}, err
	}
	imageReq.Header.Set("User-Agent", "NotaX")
	imageRes, err := client.Do(imageReq)
	if err != nil {
		return Challenge{}, fmt.Errorf("obter CAPTCHA da SEFAZ: %w", err)
	}
	defer imageRes.Body.Close()
	if imageRes.StatusCode != http.StatusOK {
		return Challenge{}, errors.New("não foi possível obter o CAPTCHA da SEFAZ")
	}
	image, err := io.ReadAll(io.LimitReader(imageRes.Body, 1<<20))
	if err != nil || len(image) == 0 || len(image) >= 1<<20 {
		return Challenge{}, errors.New("CAPTCHA da SEFAZ inválido")
	}
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Challenge{}, err
	}
	id := base64.RawURLEncoding.EncodeToString(raw[:])
	c.mu.Lock()
	for key, session := range c.sessions {
		if time.Now().After(session.expires) {
			delete(c.sessions, key)
		}
	}
	c.sessions[id] = formSession{jar: jar, action: actionURL.String(), expires: time.Now().Add(5 * time.Minute)}
	c.mu.Unlock()
	mediaType := strings.TrimSpace(strings.Split(imageRes.Header.Get("Content-Type"), ";")[0])
	if mediaType == "" {
		mediaType = "image/jpeg"
	}
	return Challenge{SessionID: id, Image: "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(image), MediaType: mediaType}, nil
}

// ErrSessionExpired: a sessão da imagem venceu, já foi usada ou é desconhecida.
var ErrSessionExpired = errors.New("sessão da consulta expirada")

const maxFrames = 5

// SubmitConsultation envia a chave e o código digitado pela pessoa. A resposta traz
// só a moldura: a nota fica em uma página interna, que depende da mesma sessão.
// Devolve a resposta e, depois dela, as páginas internas, todas em UTF-8.
func (c *Client) SubmitConsultation(ctx context.Context, sessionID, accessKey, captcha string) ([][]byte, error) {
	c.mu.Lock()
	session, ok := c.sessions[sessionID]
	delete(c.sessions, sessionID)
	c.mu.Unlock()
	if !ok || time.Now().After(session.expires) {
		return nil, ErrSessionExpired
	}
	client := c.withJar(session.jar)
	form := url.Values{"fase": {"1"}, "txtChaveAcessoNFe": {accessKey}, "txtCodigoImpresso": {captcha}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, session.action, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("endereço de consulta inválido")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	page, err := load(client, req)
	if err != nil {
		return nil, err
	}
	pages := [][]byte{page}
	for _, address := range c.frames(page, req.URL) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Referer", session.action)
		// Uma página interna que falha não impede a leitura das outras.
		if frame, err := load(client, req); err == nil {
			pages = append(pages, frame)
		}
	}
	return pages, nil
}

var printPage = regexp.MustCompile(`[\w./-]*imprimirNFCe\.do[^'"\s<>)]*`)

// frames lista as páginas internas, sem repetir. O formulário de volta indica que
// a consulta foi recusada, e não há o que buscar.
func (c *Client) frames(page []byte, base *url.URL) (out []string) {
	if _, _, err := consultFormFields(page); err == nil {
		return nil
	}
	doc, err := xhtml.Parse(bytes.NewReader(page))
	if err != nil {
		return nil
	}
	add := func(ref string) {
		if ref = strings.TrimSpace(ref); ref == "" || len(out) == maxFrames {
			return
		}
		if u, err := base.Parse(ref); err == nil && c.allowed(u.String()) && u.String() != base.String() && !slices.Contains(out, u.String()) {
			out = append(out, u.String())
		}
	}
	for n := range doc.Descendants() {
		switch {
		case n.Type != xhtml.ElementNode:
		case n.Data == "iframe" || n.Data == "frame" || n.Data == "embed":
			add(nodeAttr(n, "src"))
		case n.Data == "object":
			add(nodeAttr(n, "data"))
		}
	}
	// A versão de impressão tem a mesma nota, caso a moldura mude.
	if m := printPage.Find(page); m != nil {
		add(html.UnescapeString(string(m)))
	}
	add("imprimirNFCe.do?acao=imprimir")
	return out
}

func (c *Client) withJar(jar http.CookieJar) *http.Client {
	return &http.Client{Transport: c.http.Transport, Timeout: c.http.Timeout, CheckRedirect: c.http.CheckRedirect, Jar: jar}
}

func (c *Client) allowed(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.User == nil && slices.Contains(c.hosts, u.Host)
}

func consultFormFields(page []byte) (action, image string, err error) {
	doc, err := xhtml.Parse(strings.NewReader(string(page)))
	if err != nil {
		return "", "", errors.New("formulário da SEFAZ inválido")
	}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			if n.Data == "form" && nodeAttr(n, "id") == "frmNavegar" {
				action = nodeAttr(n, "action")
			}
			if n.Data == "img" && nodeAttr(n, "id") == "imgAntiRobo" {
				image = nodeAttr(n, "src")
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if action == "" || image == "" {
		return "", "", errors.New("formulário da SEFAZ mudou de formato")
	}
	return action, image, nil
}

func nodeAttr(n *xhtml.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// PublicDialer só conecta a endereços públicos, na porta 443.
func PublicDialer() *net.Dialer {
	return &net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}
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
	if strings.Contains(u.Query().Get("p"), domain.DemoIssuer) {
		return nil, errors.New("nota de demonstração: não é consultada")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("endereço de consulta inválido")
	}
	return load(c.http, req)
}

// load devolve a página em UTF-8, sem o endereço nas mensagens de erro.
func load(client *http.Client, req *http.Request) ([]byte, error) {
	req.Header.Set("User-Agent", "NotaX")
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(req)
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

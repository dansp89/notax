// Package sefaz fala com os serviços nacionais da NF-e: a distribuição de
// documentos e o registro da Ciência da Operação.
package sefaz

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"notax/api/internal/modules/nfce/infrastructure/sefaz"
	"notax/api/internal/modules/nfe/certificate"
)

const (
	distributionURL = "https://www1.nfe.fazenda.gov.br/NFeDistribuicaoDFe/NFeDistribuicaoDFe.asmx"
	distributionNS  = "http://www.portalfiscal.inf.br/nfe/wsdl/NFeDistribuicaoDFe"
	eventURL        = "https://www.nfe.fazenda.gov.br/NFeRecepcaoEvento4/NFeRecepcaoEvento4.asmx"
	eventNS         = "http://www.portalfiscal.inf.br/nfe/wsdl/NFeRecepcaoEvento4"

	maxResponse = 40 << 20
)

// O serviço de eventos usa esta raiz da Let's Encrypt, ainda ausente das listas
// comuns. Origem: https://letsencrypt.org/certificates/
//
//go:embed isrg-root-yr.pem
var rootYR []byte

type Client struct{ roots *x509.CertPool }

func NewClient() (*Client, error) {
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, err
	}
	if !roots.AppendCertsFromPEM(rootYR) {
		return nil, errors.New("raiz da Let's Encrypt inválida")
	}
	return &Client{roots}, nil
}

// Distribute pede os documentos posteriores ao NSU.
func (c *Client) Distribute(ctx context.Context, cert certificate.Certificate, uf string, nsu int64) (Batch, error) {
	body := `<nfeDistDFeInteresse xmlns="` + distributionNS + `"><nfeDadosMsg>` + distributionRequest(cert.CNPJ, uf, nsu) + `</nfeDadosMsg></nfeDistDFeInteresse>`
	raw, err := c.post(ctx, cert, distributionURL, distributionNS+"/nfeDistDFeInteresse", body)
	if err != nil {
		return Batch{}, err
	}
	return ParseBatch(raw)
}

// Acknowledge registra a Ciência da Operação de até 20 notas.
func (c *Client) Acknowledge(ctx context.Context, cert certificate.Certificate, keys []string) (map[string]EventResult, error) {
	envelope, err := EventRequest(cert, keys, time.Now())
	if err != nil {
		return nil, err
	}
	raw, err := c.post(ctx, cert, eventURL, eventNS+"/nfeRecepcaoEvento", `<nfeDadosMsg xmlns="`+eventNS+`">`+envelope+`</nfeDadosMsg>`)
	if err != nil {
		return nil, err
	}
	return ParseEvents(raw)
}

func (c *Client) post(ctx context.Context, cert certificate.Certificate, address, action, body string) ([]byte, error) {
	pair := cert.TLS()
	transport := &http.Transport{
		DialContext: sefaz.PublicDialer().DialContext, TLSHandshakeTimeout: 15 * time.Second, DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{
			RootCAs: c.roots, MinVersion: tls.VersionTLS12,
			// O servidor só pede o certificado depois de ler o endereço, por
			// renegociação, que não existe no TLS 1.3.
			MaxVersion: tls.VersionTLS12, Renegotiation: tls.RenegotiateOnceAsClient,
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &pair, nil },
		},
	}
	client := &http.Client{Timeout: time.Minute, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader([]byte(
		`<?xml version="1.0" encoding="utf-8"?><soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope"><soap12:Body>`+body+`</soap12:Body></soap12:Envelope>`)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `application/soap+xml; charset=utf-8; action="`+action+`"`)
	req.Header.Set("User-Agent", "NotaX")
	res, err := client.Do(req)
	if err != nil {
		var e *url.Error
		if errors.As(err, &e) {
			err = e.Err
		}
		return nil, fmt.Errorf("acessar a SEFAZ: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, StatusError(res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err == nil && len(data) > maxResponse {
		err = errors.New("a resposta da SEFAZ é grande demais")
	}
	return data, err
}

// StatusError é uma recusa HTTP; 403 costuma indicar certificado não aceito.
type StatusError int

func (e StatusError) Error() string { return fmt.Sprintf("a SEFAZ respondeu com status %d", int(e)) }

// decode localiza o elemento em qualquer nível do envelope.
func decode(data []byte, name string, out any) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("resposta da SEFAZ sem %s", name)
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local == name {
			return dec.DecodeElement(out, &start)
		}
	}
}

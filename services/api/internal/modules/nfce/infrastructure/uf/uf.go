// Package uf reúne o que varia por unidade federativa. Para incluir outra UF,
// registre um adaptador aqui e habilite o código em module_settings.
package uf

import (
	"net/url"
	"slices"

	"notax/api/internal/core/apperr"
	"notax/api/internal/documents"
	"notax/api/internal/modules/nfce/domain"
)

type Adapter interface {
	// CheckQRCode confirma que o endereço pertence à SEFAZ da UF.
	CheckQRCode(q domain.QRCode) error
	// LookupPage é a página oficial, aberta pelo próprio usuário.
	LookupPage() string
	// QRCodePage monta o endereço que o QR Code abre, a partir do parâmetro já validado.
	QRCodePage(params string) string
	// ParsePage lê a nota exibida nesse endereço.
	ParsePage(page []byte, key domain.AccessKey) (documents.Identification, documents.Content, error)
	// FormError é a recusa mostrada pelo formulário de consulta, como o código
	// errado. Vazio: a página não é uma recusa.
	FormError(page []byte) string
}

var adapters = map[string]Adapter{"13": amazonas{}}

func For(code string) (Adapter, bool) {
	a, ok := adapters[code]
	return a, ok
}

type amazonas struct{}

var amazonasHosts = []string{"sistemas.sefaz.am.gov.br", "www.sefaz.am.gov.br"}

// PageHosts são os únicos domínios que o servidor consulta.
var PageHosts = []string{"sistemas.sefaz.am.gov.br"}

func (amazonas) CheckQRCode(q domain.QRCode) error {
	if !slices.Contains(amazonasHosts, q.Host) {
		return apperr.New(apperr.KindUnprocessable, "QR_CODE_HOST_NOT_ALLOWED", "O endereço deste QR Code não pertence à SEFAZ do Amazonas.")
	}
	return nil
}

func (amazonas) LookupPage() string {
	return "https://sistemas.sefaz.am.gov.br/nfceweb/formConsulta.do"
}

func (amazonas) QRCodePage(params string) string {
	return "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p=" + url.QueryEscape(params)
}

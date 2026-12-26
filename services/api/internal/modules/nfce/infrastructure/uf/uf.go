// Package uf reúne o que varia por unidade federativa. Para incluir outra UF,
// registre um adaptador aqui e habilite o código em module_settings.
package uf

import (
	"slices"

	"notax/api/internal/core/apperr"
	"notax/api/internal/modules/nfce/domain"
)

type Adapter interface {
	// CheckQRCode confirma que o endereço pertence à SEFAZ da UF.
	CheckQRCode(q domain.QRCode) error
	// LookupPage é a página oficial, aberta pelo próprio usuário.
	LookupPage() string
}

var adapters = map[string]Adapter{"13": amazonas{}}

func For(code string) (Adapter, bool) {
	a, ok := adapters[code]
	return a, ok
}

type amazonas struct{}

var amazonasHosts = []string{"sistemas.sefaz.am.gov.br", "www.sefaz.am.gov.br"}

func (amazonas) CheckQRCode(q domain.QRCode) error {
	if !slices.Contains(amazonasHosts, q.Host) {
		return apperr.New(apperr.KindUnprocessable, "QR_CODE_HOST_NOT_ALLOWED", "O endereço deste QR Code não pertence à SEFAZ do Amazonas.")
	}
	return nil
}

func (amazonas) LookupPage() string {
	return "https://sistemas.sefaz.am.gov.br/nfceweb/formConsulta.do"
}

package application

import (
	"context"
	"time"

	"notax/api/internal/accounting"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
)

// PDF gera o mesmo arquivo que vai no pacote do mês, com os dados atuais da nota.
func (s *Service) PDF(ctx context.Context, a Actor, id identity.ID, layout accounting.Layout) (name string, data []byte, err error) {
	if layout != accounting.LayoutNotaX && layout != accounting.LayoutSEFAZ {
		return "", nil, apperr.Validation(map[string]string{"layout": "Use notax ou sefaz."})
	}
	d, err := s.Get(ctx, a, id)
	if err != nil {
		return "", nil, err
	}
	if err := s.limiter.Allow(ctx, rulePDF, a.UserID.String()); err != nil {
		return "", nil, err
	}
	options, err := accounting.LoadPDFOptions(ctx, s.pool, a.WorkspaceID)
	if err != nil {
		return "", nil, err
	}
	if layout == accounting.LayoutSEFAZ {
		if !accounting.HasSEFAZLayout(d.Detail) {
			return "", nil, apperr.New(apperr.KindUnprocessable, "LAYOUT_UNAVAILABLE", "O layout da SEFAZ precisa dos itens da NFC-e.")
		}
		data, err = accounting.SEFAZPDF(d.Detail, options, time.Now())
		return accounting.NoteName(d.Summary) + "_layout-SEFAZ.pdf", data, err
	}
	data, err = accounting.NotePDF(d.Detail, options, time.Now())
	return accounting.NoteName(d.Summary) + ".pdf", data, err
}

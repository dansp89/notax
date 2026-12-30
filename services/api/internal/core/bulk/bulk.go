// Package bulk reúne as regras das ações sobre vários registros de uma vez.
package bulk

import (
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
)

// maxIDs limita a escolha um a um. Para mais registros, há o filtro, sem limite.
const maxIDs = 1000

// Selection são os registros marcados ou todos os que atendem ao filtro.
type Selection[F any] struct {
	IDs    []identity.ID `json:"ids"`
	Filter *F            `json:"filter"`
	// DryRun só conta. Expected é a quantidade que a pessoa confirmou: se o filtro
	// passou a alcançar outra, nada é feito.
	DryRun   bool `json:"dryRun"`
	Expected *int `json:"expected"`
}

type Result struct {
	Count   int `json:"count"`
	Skipped int `json:"skipped"` // escolhidos, mas que não admitem a ação
}

// Check valida a escolha e devolve o filtro, vazio quando ela é por identificadores.
func (s Selection[F]) Check() (f F, err error) {
	switch {
	case (s.Filter == nil) == (len(s.IDs) == 0):
		return f, apperr.Validation(map[string]string{"ids": "Informe os registros ou um filtro."})
	case len(s.IDs) > maxIDs:
		return f, apperr.Validation(map[string]string{"ids": "Escolha até 1.000 de cada vez ou use o filtro."})
	case !s.DryRun && s.Expected == nil:
		return f, apperr.Validation(map[string]string{"expected": "Informe a quantidade confirmada."})
	}
	for _, id := range s.IDs {
		if _, err := identity.Parse(id.String()); err != nil {
			return f, apperr.Validation(map[string]string{"ids": "Identificador inválido."})
		}
	}
	if s.Filter != nil {
		f = *s.Filter
	}
	return f, nil
}

// Confirm compara com a quantidade confirmada.
func (s Selection[F]) Confirm(count int) error {
	if s.Expected != nil && *s.Expected != count {
		return apperr.New(apperr.KindConflict, "SELECTION_CHANGED", "A lista mudou depois da confirmação, e nada foi alterado. Confira e tente de novo.")
	}
	return nil
}

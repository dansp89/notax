// Package decimal representa valores fiscais de forma exata, sem ponto flutuante.
package decimal

import (
	"database/sql/driver"
	"fmt"
	"math/big"
	"strings"
)

// Decimal é o texto decimal não negativo do documento, preservado como declarado.
type Decimal string

// Parse exige no máximo os dígitos inteiros e decimais informados.
func Parse(s string, intDigits, fracDigits int) (Decimal, error) {
	whole, frac, dot := strings.Cut(s, ".")
	if !digits(whole) || len(whole) > intDigits || (dot && !digits(frac)) || len(frac) > fracDigits {
		return "", fmt.Errorf("decimal inválido: %.40q", s)
	}
	return Decimal(s), nil
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func (d Decimal) Value() (driver.Value, error) { return string(d), nil }

func (d Decimal) rat() *big.Rat {
	r, ok := new(big.Rat).SetString(string(d))
	if !ok {
		return new(big.Rat)
	}
	return r
}

// SumEquals compara a soma exata das parcelas com o total.
func SumEquals(total Decimal, parts ...Decimal) bool {
	sum := new(big.Rat)
	for _, p := range parts {
		sum.Add(sum, p.rat())
	}
	return sum.Cmp(total.rat()) == 0
}

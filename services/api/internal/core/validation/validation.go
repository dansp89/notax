// Package validation reúne validações de entrada reutilizáveis.
package validation

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"notax/api/internal/core/apperr"
)

type Errors map[string]string

func (e Errors) Err() error {
	if len(e) == 0 {
		return nil
	}
	return apperr.Validation(e)
}

// Name remove espaços das pontas e exige de 1 a 120 caracteres sem controles.
func (e Errors) Name(field, value string) string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		e[field] = "Campo obrigatório."
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		e[field] = "Contém caracteres inválidos."
	case utf8.RuneCountInString(value) > 120:
		e[field] = "Use no máximo 120 caracteres."
	}
	return value
}

// Email exige um domínio completo: "ana@exemplo" costuma ser erro de digitação.
func (e Errors) Email(field, value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	addr, err := mail.ParseAddress(value)
	_, domain, _ := strings.Cut(value, "@")
	if err != nil || addr.Address != value || len(value) > 254 || strings.ContainsFunc(value, unicode.IsControl) || !strings.Contains(domain, ".") {
		e[field] = "Informe um e-mail válido."
	}
	return value
}

func (e Errors) Password(field, value string) {
	switch {
	case !utf8.ValidString(value):
		e[field] = "Contém caracteres inválidos."
	case utf8.RuneCountInString(value) < 10:
		e[field] = "Use pelo menos 10 caracteres."
	case len(value) > 256:
		e[field] = "A senha é longa demais."
	}
}

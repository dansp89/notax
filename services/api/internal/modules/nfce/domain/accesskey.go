// Package domain contém as regras da NFC-e, sem dependência de transporte ou banco.
package domain

import (
	"regexp"
	"strconv"
	"strings"

	"notax/api/internal/core/apperr"
)

const (
	Model    = "65"
	ModelNFe = "55" // só entra pela busca automática
)

// Models são os documentos listados e revisados como notas.
var Models = []string{ModelNFe, Model}

// AccessKey é uma chave de acesso de 44 caracteres já validada.
type AccessKey string

// O CNPJ pode conter letras (Nota Técnica Conjunta 2025.001).
var keyPattern = regexp.MustCompile(`^[0-9]{6}[A-Z0-9]{12}[0-9]{26}$`)

func invalidKey(message string) error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_ACCESS_KEY", message)
}

// ParseAccessKey aceita espaços entre os grupos, como na impressão do DANFE.
func ParseAccessKey(s string) (AccessKey, error) { return parseKey(s, Model) }

func parseKey(s, model string) (AccessKey, error) {
	s = strings.ToUpper(strings.Join(strings.Fields(s), ""))
	if len(s) != 44 {
		return "", invalidKey("A chave de acesso deve ter 44 caracteres.")
	}
	if !keyPattern.MatchString(s) {
		return "", invalidKey("A chave de acesso contém caracteres inválidos.")
	}
	if checkDigit(s[:43]) != s[43] {
		return "", invalidKey("A chave de acesso está incorreta. Confira os caracteres digitados.")
	}
	k := AccessKey(s)
	if month, _ := strconv.Atoi(s[4:6]); month < 1 || month > 12 {
		return "", invalidKey("A chave de acesso indica um mês inválido.")
	}
	if k.Model() != model {
		return "", apperr.New(apperr.KindUnprocessable, "MODEL_NOT_SUPPORTED", "Este documento não é uma NFC-e (modelo 65).")
	}
	return k, nil
}

// issuedByTaxOffice indica a nota avulsa (séries 890 a 899), cuja chave leva o
// CNPJ da secretaria e não o do emitente.
func (k AccessKey) issuedByTaxOffice() bool {
	s := k.Series()
	return k.Model() == ModelNFe && s >= 890 && s <= 899
}

// checkDigit aplica módulo 11 com pesos de 2 a 9, da direita para a esquerda.
// Cada caractere vale seu código ASCII menos 48.
func checkDigit(s string) byte {
	sum, weight := 0, 2
	for i := len(s) - 1; i >= 0; i-- {
		sum += int(s[i]-'0') * weight
		if weight++; weight > 9 {
			weight = 2
		}
	}
	if r := sum % 11; r > 1 {
		return byte('0' + 11 - r)
	}
	return '0'
}

func (k AccessKey) UF() string           { return string(k[0:2]) }
func (k AccessKey) Competence() string   { return "20" + string(k[2:4]) + "-" + string(k[4:6]) }
func (k AccessKey) Model() string        { return string(k[20:22]) }
func (k AccessKey) Series() int          { return atoi(k[22:25]) }
func (k AccessKey) Number() int          { return atoi(k[25:34]) }
func (k AccessKey) EmissionType() string { return string(k[34:35]) }

// IssuerTaxID devolve o CNPJ ou, nas séries 920 a 969, o CPF do emitente.
func (k AccessKey) IssuerTaxID() string {
	if s := k.Series(); s >= 920 && s <= 969 {
		return string(k[9:20])
	}
	return string(k[6:20])
}

func atoi(k AccessKey) int {
	n, _ := strconv.Atoi(string(k)) // o formato já garante dígitos
	return n
}

// FindAccessKey procura uma chave de NFC-e em um texto lido de uma foto. Confere
// também o CNPJ: um caractere lido errado não pode virar outra nota.
func FindAccessKey(text string) (AccessKey, bool) {
	all := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, strings.ToUpper(text))
	for i := 0; i+44 <= len(all); i++ {
		if k, err := ParseAccessKey(all[i : i+44]); err == nil && k.issuerIsValid() {
			return k, true
		}
	}
	return "", false
}

func (k AccessKey) issuerIsValid() bool {
	if s := k.Series(); s >= 920 && s <= 969 {
		return true // CPF no lugar do CNPJ
	}
	id := string(k[6:20])
	return checkDigit(id[:12]) == id[12] && checkDigit(id[:13]) == id[13]
}

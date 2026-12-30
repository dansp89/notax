package domain

import (
	"regexp"
	"strings"
)

// Printed é o que se leu de um cupom. Em Key, "?" marca um caractere ilegível. Os
// outros campos vêm de outros pontos do papel e repetem partes da chave.
type Printed struct {
	Key, TaxID, IssuedAt, Series, Number string
}

var (
	printedDate = regexp.MustCompile(`(\d{2})/(\d{2})/(?:20)?(\d{2})\b`)
	notInKey    = regexp.MustCompile(`[^A-Z0-9?]`)
	notDigit    = regexp.MustCompile(`\D`)
)

// Reading é o resultado da leitura de uma foto. Key só existe quando a chave passa em
// todas as conferências; sem ela, Draft é o que se leu, para a pessoa completar.
// Doubts são as posições, a partir de zero, que vale conferir no papel.
type Reading struct {
	Key    AccessKey
	Draft  string
	Doubts []int
}

// AccessKey devolve só uma chave que passa em todas as conferências.
func (p Printed) AccessKey() (AccessKey, bool) {
	k := p.Reading().Key
	return k, k != ""
}

const (
	keySize = 44
	tail    = 10 // forma de emissão, código numérico e dígito verificador
	// Com mais do que isto por conferir, digitar a chave é mais fácil que corrigir.
	maxDoubts = 24
)

// Reading junta a chave lida aos dados repetidos no cupom, impressos maiores. O código
// numérico, que não se repete em lugar nenhum, nunca é deduzido.
func (p Printed) Reading() Reading {
	read := notInKey.ReplaceAllString(strings.ToUpper(p.Key), "")
	if k, ok := FindAccessKey(read); ok {
		return Reading{Key: k}
	}
	if len(read) < tail {
		return Reading{}
	}
	// Cada parte vale pela impressão maior ou, sem ela, pelo que se leu na chave.
	part := func(printed string, from, to int) string {
		if len(printed) == to-from {
			return printed
		}
		if len(read) == keySize {
			return read[from:to]
		}
		return strings.Repeat("?", to-from)
	}
	pad := func(s string, size int) string {
		if s = notDigit.ReplaceAllString(s, ""); s == "" || len(s) > size {
			return ""
		}
		return strings.Repeat("0", size-len(s)) + s
	}
	month := ""
	if d := printedDate.FindStringSubmatch(p.IssuedAt); d != nil {
		month = d[3] + d[2]
	}
	uf := read[:2]
	if strings.Contains(uf, "?") {
		uf = "13" // por enquanto, só o Amazonas é atendido
	}
	taxID := strings.ReplaceAll(notInKey.ReplaceAllString(strings.ToUpper(p.TaxID), ""), "?", "")
	whole := []byte(uf + part(month, 2, 6) + part(taxID, 6, 20) + Model + part(pad(p.Series, 3), 22, 25) + part(pad(p.Number, 9), 25, 34) + read[len(read)-tail:])
	doubtful := [keySize]bool{}
	for i, c := range whole {
		if letter := c >= 'A' && c <= 'Z'; letter && (i < 6 || i >= 18) {
			whole[i] = '?'
		}
		// As duas impressões discordam, ou só uma delas pôde ser lida.
		doubtful[i] = whole[i] == '?' || len(read) == keySize && read[i] != whole[i]
	}
	out := Reading{}
	if k, err := ParseAccessKey(string(whole)); err == nil && k.issuerIsValid() {
		out.Key = k
	} else {
		if len(read) < keySize-4 || len(read) > keySize+4 {
			return Reading{}
		}
		out.Draft = string(whole)
		mark := func(from, to int) {
			for i := from; i < to; i++ {
				doubtful[i] = true
			}
		}
		if len(read) != keySize {
			mark(keySize-tail, keySize) // faltou ou sobrou um caractere, e não se sabe onde
		}
		if !strings.Contains(out.Draft[6:20], "?") && !AccessKey(out.Draft).issuerIsValid() {
			mark(6, 20)
		} else if doubtful == [keySize]bool{} {
			mark(keySize-tail, keySize) // o resto foi conferido com outra parte do cupom
		}
	}
	for i, d := range doubtful {
		if d {
			out.Doubts = append(out.Doubts, i)
		}
	}
	if out.Key == "" && len(out.Doubts) > maxDoubts {
		return Reading{}
	}
	return out
}

package domain

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/decimal"
)

// QRCode reúne o que o código impresso informa. Os campos de data e valor
// existem somente nas notas emitidas em contingência.
type QRCode struct {
	Key       AccessKey
	Version   string
	Host      string
	Params    string // conteúdo do parâmetro "p"
	IssueDate string // AAAA-MM-DD
	Total     decimal.Decimal
}

const offlineEmission = "9"

func invalidQR() error {
	return apperr.New(apperr.KindUnprocessable, "INVALID_QR_CODE", "Este QR Code não é de uma NFC-e válida.")
}

func NotProduction() error {
	return apperr.New(apperr.KindUnprocessable, "NOT_PRODUCTION", "Esta nota foi emitida em ambiente de testes e não tem valor fiscal.")
}

// ParseQRCode interpreta as versões 2 e 3 (NT 2025.001) sem acessar a URL.
//
//	v2 on-line:      chave|2|tpAmb|idCSC|hash
//	v2 contingência: chave|2|tpAmb|dia|vNF|digVal|idCSC|hash
//	v3 on-line:      chave|3|tpAmb
//	v3 contingência: chave|3|tpAmb|dia|vNF|tpIdDest|idDest|assinatura
//
// O hash e a assinatura não são verificados aqui.
func ParseQRCode(raw string) (QRCode, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2000 {
		return QRCode{}, invalidQR()
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Port() != "" || u.Hostname() == "" {
		return QRCode{}, invalidQR()
	}
	params := u.Query().Get("p")
	if strings.ContainsFunc(params, func(r rune) bool { return r < ' ' || r > '~' }) { // o leiaute só usa ASCII
		return QRCode{}, invalidQR()
	}
	parts := strings.Split(params, "|")
	if len(parts) < 3 {
		return QRCode{}, invalidQR()
	}
	key, err := ParseAccessKey(parts[0])
	if err != nil {
		return QRCode{}, err
	}
	q := QRCode{Key: key, Version: parts[1], Host: strings.ToLower(u.Hostname()), Params: params}
	online := map[string]int{"2": 5, "3": 3}[q.Version]
	offline := key.EmissionType() == offlineEmission
	if online == 0 || (offline && len(parts) != 8) || (!offline && len(parts) != online) {
		return QRCode{}, invalidQR()
	}
	switch parts[2] {
	case "1":
	case "2":
		return QRCode{}, NotProduction()
	default:
		return QRCode{}, invalidQR()
	}
	if offline {
		day, err := strconv.Atoi(parts[3])
		if err != nil || day < 1 || day > 31 {
			return QRCode{}, invalidQR()
		}
		month, err := time.Parse("2006-01", key.Competence())
		if err != nil {
			return QRCode{}, invalidQR()
		}
		date := month.AddDate(0, 0, day-1)
		if date.Month() != month.Month() {
			return QRCode{}, invalidQR()
		}
		q.IssueDate = date.Format(time.DateOnly)
		if q.Total, err = decimal.Parse(parts[4], 13, 2); err != nil {
			return QRCode{}, invalidQR()
		}
	}
	return q, nil
}

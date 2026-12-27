// Package accounting organiza as notas por competência e gera pacotes contábeis.
// Ele consolida o que os documentos declaram; não apura tributos nem créditos.
package accounting

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
)

const (
	StatusOpen    = "open"
	StatusClosing = "closing" // o pacote está sendo gerado
	StatusClosed  = "closed"

	PendingData      = "MISSING_DATA"
	PendingTotal     = "MISSING_TOTAL"
	PendingIssueDate = "MISSING_ISSUE_DATE"
	PendingManual    = "MANUAL_DATA"
	PendingStatus    = "FISCAL_STATUS_UNKNOWN"
	PendingCancelled = "CANCELLED"
)

// Period é uma competência com seus números atuais.
type Period struct {
	ID            identity.ID     `json:"id"`
	Competence    string          `json:"competence"`
	Status        string          `json:"status"`
	ClosedAt      *time.Time      `json:"closedAt"`
	ClosedByName  *string         `json:"closedByName"`
	DocumentCount int             `json:"documentCount"`
	TotalAmount   decimal.Decimal `json:"totalAmount"`
	// ChangedAfterClosing conta as notas novas ou completadas depois do último pacote.
	ChangedAfterClosing int `json:"changedAfterClosing"`
	// ClosingDone conta as notas que já entraram no pacote em geração.
	ClosingDone int `json:"closingDone"`
	// ClosingError explica por que o último fechamento não terminou.
	ClosingError *string `json:"closingError"`
}

// Summary consolida uma competência.
type Summary struct {
	Competence           string          `json:"competence"`
	DocumentCount        int             `json:"documentCount"`
	CompleteCount        int             `json:"completeCount"`
	ReviewedCount        int             `json:"reviewedCount"`
	WithoutTotalCount    int             `json:"withoutTotalCount"`
	ItemCount            int             `json:"itemCount"`
	TotalAmount          decimal.Decimal `json:"totalAmount"`
	Issuers              []Issuer        `json:"issuers"`
	Taxes                []TaxTotal      `json:"taxes"`
	PendingDocumentCount int             `json:"pendingDocumentCount"`
	Pending              []PendingCount  `json:"pending"`
}

type Issuer struct {
	TaxID         *string         `json:"taxId"`
	Name          *string         `json:"name"`
	DocumentCount int             `json:"documentCount"`
	TotalAmount   decimal.Decimal `json:"totalAmount"`
}

// TaxTotal soma os valores declarados nas notas. Não representa crédito.
type TaxTotal struct {
	Tax    string          `json:"tax"`
	Amount decimal.Decimal `json:"amount"`
}

type PendingCount struct {
	Code          string `json:"code"`
	DocumentCount int    `json:"documentCount"`
}

// Review é o que o usuário confere antes de fechar. Revision muda quando qualquer
// nota muda, o que impede confirmar números diferentes dos exibidos.
type Review struct {
	Summary
	Revision string `json:"revision"`
}

type Package struct {
	ID            identity.ID     `json:"id"`
	PeriodID      identity.ID     `json:"periodId"`
	Competence    string          `json:"competence"`
	Version       int             `json:"version"`
	Size          int64           `json:"size"`
	SHA256        string          `json:"sha256"`
	Summary       json.RawMessage `json:"summary"`
	CreatedByName *string         `json:"createdByName"`
	CreatedAt     time.Time       `json:"createdAt"`
	FileName      string          `json:"fileName"` // nome sugerido no download
}

// scanPackage lê o nome do workspace na última coluna e o troca pelo do arquivo.
func scanPackage(r pgx.CollectableRow) (Package, error) {
	p, err := pgx.RowToStructByPos[Package](r)
	p.FileName = packageName(p.FileName, p.Competence, p.CreatedAt)
	return p, err
}

// pendencies lista o que falta ou merece conferência em uma nota.
func pendencies(d documents.Summary) []string {
	out := []string{}
	if !d.HasContent() {
		out = append(out, PendingData)
	}
	if d.TotalAmount == nil {
		out = append(out, PendingTotal)
	}
	if d.IssueDate == nil {
		out = append(out, PendingIssueDate)
	}
	if len(d.ManualFields) > 0 {
		out = append(out, PendingManual)
	}
	if d.DataSource == documents.SourceXML && d.FiscalStatus == documents.FiscalUnknown {
		out = append(out, PendingStatus)
	}
	if d.FiscalStatus == documents.FiscalCancelled {
		out = append(out, PendingCancelled)
	}
	return append(out, d.Warnings...)
}

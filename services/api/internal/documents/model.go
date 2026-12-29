// Package documents mantém o modelo fiscal comum a todos os módulos.
package documents

import (
	"encoding/json"
	"time"

	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
)

const (
	SourceAccessKey = "access_key"
	SourceQRCode    = "qr_code"
	SourceSEFAZ     = "sefaz" // página oficial aberta pelo QR Code
	SourceXML       = "xml"

	StatusIdentified = "identified"
	StatusRetrieved  = "retrieved"
	StatusReviewed   = "reviewed"

	FiscalUnknown    = "unknown"
	FiscalAuthorized = "authorized"
	FiscalCancelled  = "cancelled"

	StatusSourceXML   = "xml_protocol"
	StatusSourceSEFAZ = "sefaz_page"

	OutcomeCreated   = "created"
	OutcomeCompleted = "completed"
	OutcomeDuplicate = "duplicate"

	RoleIssuer    = "issuer"
	RoleRecipient = "recipient"

	WarningItemsTotal = "ITEMS_TOTAL_MISMATCH"
	WarningNotice     = "SEFAZ_NOTICE" // a página oficial traz um aviso que o sistema não interpreta
)

// Identification é o mínimo conhecido de um documento. Campos nulos são
// informações que a fonte não forneceu.
type Identification struct {
	Model, AccessKey, UF string
	Series, Number       int
	IssuerTaxID          string
	Competence           string
	IssueDate            *string
	Total                *decimal.Decimal
	Source               string
}

// Content são os dados lidos do arquivo fiscal ou da página oficial. O que a
// fonte não informa fica vazio.
type Content struct {
	IssuedAt       *time.Time
	Products       *decimal.Decimal
	Discount       *decimal.Decimal
	ApproxTaxes    *decimal.Decimal
	Change         *decimal.Decimal
	Authorization  *Authorization
	SignatureValue string // DigestValue declarado
	// SignatureVerified: a assinatura digital do arquivo é de quem emitiu a nota.
	SignatureVerified bool
	Parties           []Party
	Items             []Item
	Payments          []Payment
	Warnings          []string
	IssueTime         *string  // HH:MM:SS, a hora local escrita na nota
	Receipt           *Receipt // só na página oficial
}

// Receipt é o texto da página oficial, como foi mostrado. Serve ao PDF; os dados
// usados em cálculos têm campos próprios.
type Receipt struct {
	Address  string           `json:"address"`
	Totals   []ReceiptLine    `json:"totals"`
	Sections []ReceiptSection `json:"sections"`
}

type ReceiptLine struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type ReceiptSection struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

type Authorization struct {
	Protocol string
	At       *time.Time
	Source   string
}

type Party struct {
	Role              string  `json:"role"`
	Name              *string `json:"name"`
	TradeName         *string `json:"tradeName"`
	TaxIDType         *string `json:"taxIdType"`
	TaxID             *string `json:"taxId"`
	StateRegistration *string `json:"stateRegistration"`
	City              *string `json:"city"`
	UF                *string `json:"uf"`
}

type Item struct {
	ID              identity.ID      `json:"id"`
	Position        int              `json:"position"`
	Code            string           `json:"code"`
	GTIN            *string          `json:"gtin"`
	Description     string           `json:"description"`
	NCM             *string          `json:"ncm"`
	CEST            *string          `json:"cest"`
	CFOP            *string          `json:"cfop"`
	Unit            string           `json:"unit"`
	Quantity        decimal.Decimal  `json:"quantity"`
	UnitPrice       decimal.Decimal  `json:"unitPrice"`
	GrossAmount     decimal.Decimal  `json:"grossAmount"`
	DiscountAmount  *decimal.Decimal `json:"discountAmount"`
	ApproxTaxes     *decimal.Decimal `json:"approxTaxesAmount"`
	IncludedInTotal bool             `json:"includedInTotal"`
	Taxes           []Tax            `json:"taxes" db:"-"`
}

type Tax struct {
	Tax           string           `json:"tax"`
	SituationCode *string          `json:"situationCode"`
	BaseAmount    *decimal.Decimal `json:"baseAmount"`
	Rate          *decimal.Decimal `json:"rate"`
	Amount        *decimal.Decimal `json:"amount"`
	Details       json.RawMessage  `json:"details"`
}

type Payment struct {
	Position   int             `json:"position"`
	MethodCode string          `json:"methodCode"`
	Amount     decimal.Decimal `json:"amount"`
}

// Summary é a visão de listagem.
type Summary struct {
	ID                 identity.ID      `json:"id"`
	Model              string           `json:"model"`
	AccessKey          *string          `json:"accessKey"`
	UF                 string           `json:"uf"`
	Series             *int             `json:"series"`
	Number             *int             `json:"number"`
	IssuerTaxID        *string          `json:"issuerTaxId"`
	IssuerName         *string          `json:"issuerName"`
	IssueDate          *string          `json:"issueDate"`
	Competence         string           `json:"competence"`
	TotalAmount        *decimal.Decimal `json:"totalAmount"`
	DataSource         string           `json:"dataSource"`
	ProcessingStatus   string           `json:"processingStatus"`
	FiscalStatus       string           `json:"fiscalStatus"`
	FiscalStatusSource *string          `json:"fiscalStatusSource"`
	SignatureVerified  bool             `json:"signatureVerified"`
	Warnings           []string         `json:"warnings"`
	ManualFields       []string         `json:"manualFields"`
	CreatedAt          time.Time        `json:"createdAt"`
}

type Detail struct {
	Summary
	IssuedAt              *time.Time       `json:"issuedAt"`
	ProductsAmount        *decimal.Decimal `json:"productsAmount"`
	DiscountAmount        *decimal.Decimal `json:"discountAmount"`
	ApproxTaxesAmount     *decimal.Decimal `json:"approxTaxesAmount"`
	ChangeAmount          *decimal.Decimal `json:"changeAmount"`
	AuthorizationProtocol *string          `json:"authorizationProtocol"`
	AuthorizedAt          *time.Time       `json:"authorizedAt"`
	Version               int              `json:"version"`
	Notes                 *string          `json:"notes"`
	ReviewedAt            *time.Time       `json:"reviewedAt"`
	ReviewedByName        *string          `json:"reviewedByName"`
	Parties               []Party          `json:"parties"`
	Items                 []Item           `json:"items"`
	Payments              []Payment        `json:"payments"`
	Receipt               *Receipt         `json:"-"` // só para o PDF: pode identificar o consumidor
}

// File descreve um arquivo original já gravado no storage privado.
type File struct {
	ID           identity.ID
	StorageKey   string
	OriginalName string
	MediaType    string
	Size         int64
	SHA256       []byte
}

// HasContent diz se a nota tem os dados completos, vindos da SEFAZ ou de um arquivo.
// Sem isso, só a chave ou o QR Code a identificam.
func (d Summary) HasContent() bool {
	return d.DataSource == SourceSEFAZ || d.DataSource == SourceXML
}

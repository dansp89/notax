package accounting

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/audit"
	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/database"
	"notax/api/internal/infrastructure/httpx"
)

const pdfOptionsKey = "pdf" // em workspace_settings

// Dados do texto lateral, na ordem em que aparecem.
var sideFields = []string{"workspace", "note", "issuer", "taxId", "date", "total", "accessKey", "sheet"}

// PDFOptions é o que o workspace escolhe para os PDF das notas, nos dois layouts.
type PDFOptions struct {
	Footer     bool     `json:"footer"`
	FooterText string   `json:"footerText"` // vazio: o texto padrão de cada layout
	Side       bool     `json:"side"`       // identifica cada folha, caso se separem
	SideFields []string `json:"sideFields"`

	workspace string
}

func defaultPDFOptions() PDFOptions {
	return PDFOptions{Footer: true, Side: true, SideFields: slices.Clone(sideFields)}
}

// LoadPDFOptions não verifica permissões: quem chama já pode ler as notas.
func LoadPDFOptions(ctx context.Context, q database.Querier, ws identity.ID) (PDFOptions, error) {
	o := defaultPDFOptions()
	var name string
	var raw []byte
	err := q.QueryRow(ctx, `SELECT w.name, s.value FROM workspaces w LEFT JOIN workspace_settings s ON s.workspace_id = w.id AND s.key = $2 WHERE w.id = $1`, ws, pdfOptionsKey).Scan(&name, &raw)
	if err != nil {
		return o, err
	}
	if raw != nil {
		o.SideFields = nil
		if err := json.Unmarshal(raw, &o); err != nil {
			return o, err
		}
	}
	o.workspace = name
	return o, nil
}

func (s *Service) PDFOptions(ctx context.Context, a Actor) (PDFOptions, error) {
	if err := s.require(ctx, a, authorization.DocumentsRead); err != nil {
		return PDFOptions{}, err
	}
	return LoadPDFOptions(ctx, s.pool, a.WorkspaceID)
}

func (s *Service) SetPDFOptions(ctx context.Context, a Actor, in PDFOptions) (PDFOptions, error) {
	if err := s.require(ctx, a, authorization.WorkspaceUpdate); err != nil {
		return in, err
	}
	in.FooterText = strings.TrimSpace(in.FooterText)
	if !utf8.ValidString(in.FooterText) || utf8.RuneCountInString(in.FooterText) > 160 || strings.ContainsFunc(in.FooterText, unicode.IsControl) {
		return in, apperr.Validation(map[string]string{"footerText": "Use até 160 caracteres, sem quebras de linha."})
	}
	for _, f := range in.SideFields {
		if !slices.Contains(sideFields, f) {
			return in, apperr.Validation(map[string]string{"sideFields": "Dado desconhecido no texto lateral."})
		}
	}
	chosen := in.SideFields
	in.SideFields = slices.DeleteFunc(slices.Clone(sideFields), func(f string) bool { return !slices.Contains(chosen, f) })
	if in.Side && len(in.SideFields) == 0 {
		return in, apperr.Validation(map[string]string{"sideFields": "Escolha pelo menos um dado para o texto lateral."})
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return in, err
	}
	return in, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_settings (id, workspace_id, key, value) VALUES ($1, $2, $3, $4)
			ON CONFLICT (workspace_id, key) DO UPDATE SET value = excluded.value, updated_at = now()`,
			identity.New(), a.WorkspaceID, pdfOptionsKey, raw); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{WorkspaceID: a.WorkspaceID, ActorID: a.UserID, Action: "workspace.pdf_changed",
			EntityType: "workspace", EntityID: a.WorkspaceID, IP: httpx.Info(ctx).IP, Metadata: map[string]any{"footer": in.Footer, "side": in.Side, "sideFields": in.SideFields}})
	})
}

func (o PDFOptions) footer(standard string) string {
	switch {
	case !o.Footer:
		return ""
	case o.FooterText != "":
		return o.FooterText
	}
	return standard
}

// side devolve as linhas do texto lateral. A chave, longa, fica em uma linha própria.
func (o PDFOptions) side(d documents.Detail) func(sheet int) []string {
	if !o.Side {
		return nil
	}
	return func(sheet int) []string {
		var first, second []string
		for _, f := range o.SideFields {
			switch f {
			case "workspace":
				first = append(first, o.workspace)
			case "note":
				first = append(first, fmt.Sprintf("%s nº %s, série %s", modelName(d.Model), integer(d.Number), integer(d.Series)))
			case "issuer":
				first = append(first, issuerName(d.Summary))
			case "taxId":
				first = append(first, taxID(d.IssuerTaxID))
			case "date":
				first = append(first, date(d.IssueDate))
			case "total":
				if d.TotalAmount != nil {
					first = append(first, money(*d.TotalAmount))
				}
			case "accessKey":
				if d.AccessKey != nil {
					second = append(second, "Chave "+formatKey(d.AccessKey))
				}
			case "sheet":
				second = append(second, fmt.Sprintf("Folha %d de {nb}", sheet))
			}
		}
		var lines []string
		for _, l := range [][]string{first, second} {
			if l = slices.DeleteFunc(l, func(s string) bool { return s == "" }); len(l) > 0 {
				lines = append(lines, strings.Join(l, "  ·  "))
			}
		}
		return lines
	}
}

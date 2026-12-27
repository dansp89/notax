package accounting

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // a imagem final não tem a base de fusos

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/decimal"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/storage"
)

var manaus = func() *time.Location {
	l, err := time.LoadLocation("America/Manaus")
	if err != nil {
		panic(err) // impossível: a base de fusos está embutida
	}
	return l
}()

type manifestWorkspace struct {
	ID   identity.ID `json:"id"`
	Name string      `json:"name"`
}

type manifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	Format        string            `json:"format"`
	FormatVersion int               `json:"formatVersion"`
	PackageID     identity.ID       `json:"packageId"`
	Version       int               `json:"version"`
	Workspace     manifestWorkspace `json:"workspace"`
	Competence    string            `json:"competence"`
	GeneratedAt   time.Time         `json:"generatedAt"`
	GeneratedBy   string            `json:"generatedBy"`
	Summary       Summary           `json:"summary"`
	Files         []manifestFile    `json:"files"`
}

type documentVersion struct {
	id       identity.ID
	version  int
	snapshot json.RawMessage
}

// builder monta o pacote a partir de um único instantâneo do banco.
type builder struct {
	ctx      context.Context
	tx       pgx.Tx
	files    storage.FileStorage
	pdf      PDFOptions
	docs     []documents.Summary
	meta     manifest
	versions []documentVersion
	zip      *zip.Writer
	names    map[string]bool // nomes já usados na pasta das notas
}

// store grava o que write produzir, calculando tamanho e hash sem manter tudo em memória.
func store(ctx context.Context, files storage.FileStorage, key string, write func(io.Writer) error) (int64, []byte, error) {
	r, w := io.Pipe()
	h, n := sha256.New(), &counter{}
	done := make(chan error, 1)
	go func() {
		err := files.Put(ctx, key, r)
		r.CloseWithError(err) // libera quem escreve se o storage falhar
		done <- err
	}()
	writeErr := write(io.MultiWriter(w, h, n))
	w.CloseWithError(writeErr)
	putErr := <-done
	if writeErr != nil {
		return 0, nil, writeErr
	}
	return n.n, h.Sum(nil), putErr
}

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return len(p), nil
}

// create abre um arquivo dentro da pasta do workspace, a única na raiz do ZIP.
func (b *builder) create(path string) (io.Writer, error) {
	return b.zip.CreateHeader(&zip.FileHeader{Name: workspaceSlug(b.meta.Workspace.Name) + "/" + path, Method: zip.Deflate, Modified: b.meta.GeneratedAt.In(manaus)})
}

func (b *builder) add(path string, data []byte) error {
	w, err := b.create(path)
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	b.meta.Files = append(b.meta.Files, manifestFile{Path: path, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])})
	return nil
}

func (b *builder) write(out io.Writer) error {
	b.zip = zip.NewWriter(out)
	docs := newTable("Emissão", "Chave de acesso", "Número", "Série", "CNPJ/CPF do emitente", "Emitente", "Valor total", "Descontos",
		"Tributos aproximados", "Origem dos dados", "Situação fiscal", "Protocolo", "Revisada por", "Campos manuais", "Observações")
	items := newTable("Chave de acesso", "Item", "Código", "GTIN", "Descrição", "NCM", "CEST", "CFOP", "Unidade", "Quantidade", "Valor unitário", "Valor bruto", "Desconto", "Compõe o total")
	taxes := newTable("Chave de acesso", "Item", "Tributo", "Situação tributária", "Base declarada", "Alíquota declarada (%)", "Valor declarado")
	pending := newTable("Emissão", "Chave de acesso", "Emitente", "Pendência")
	history := newTable("Data e hora (Manaus)", "Chave de acesso", "Usuário", "Campo", "Valor anterior", "Novo valor")

	for _, s := range b.docs {
		d, err := documents.Get(b.ctx, b.tx, b.meta.Workspace.ID, []string{s.Model}, s.ID)
		if err != nil {
			return err
		}
		key := formatKey(d.AccessKey)
		manual := make([]string, len(d.ManualFields))
		for i, f := range d.ManualFields {
			manual[i] = fieldLabel(f)
		}
		docs.row(date(d.IssueDate), key, integer(d.Number), integer(d.Series), taxID(d.IssuerTaxID), str(d.IssuerName), number(d.TotalAmount), number(d.DiscountAmount),
			number(d.ApproxTaxesAmount), label(sourceLabels, d.DataSource), label(fiscalLabels, fiscalLabel(d.Summary)), str(d.AuthorizationProtocol), str(d.ReviewedByName),
			strings.Join(manual, ", "), str(d.Notes))
		for _, i := range d.Items {
			pos := strconv.Itoa(i.Position)
			items.row(key, pos, i.Code, str(i.GTIN), i.Description, str(i.NCM), str(i.CEST), str(i.CFOP), i.Unit, number(&i.Quantity), number(&i.UnitPrice),
				number(&i.GrossAmount), number(i.DiscountAmount), map[bool]string{true: "Sim", false: "Não"}[i.IncludedInTotal])
			for _, t := range i.Taxes {
				taxes.row(key, pos, label(taxLabels, t.Tax), str(t.SituationCode), number(t.BaseAmount), number(t.Rate), number(t.Amount))
			}
		}
		for _, code := range pendencies(d.Summary) {
			pending.row(date(d.IssueDate), key, str(d.IssuerName), label(pendingLabels, code))
		}
		if err := b.history(history, d.ID, key); err != nil {
			return err
		}
		pdf, err := NotePDF(d, b.pdf, b.meta.GeneratedAt)
		if err != nil {
			return err
		}
		name := b.unique(NoteName(d.Summary)) + ".pdf"
		if err := b.add(notesFolder+name, pdf); err != nil {
			return err
		}
		if HasSEFAZLayout(d) {
			if pdf, err = SEFAZPDF(d, b.pdf, b.meta.GeneratedAt); err != nil {
				return err
			}
			if err := b.add(notesFolder+sefazFolder+name, pdf); err != nil {
				return err
			}
		}
		files, err := b.originals(d)
		if err != nil {
			return err
		}
		data, err := json.Marshal(snapshot{Document: d, Pending: pendencies(d.Summary), Files: files})
		if err != nil {
			return err
		}
		b.versions = append(b.versions, documentVersion{d.ID, d.Version, data})
	}

	purchases := newTable("CNPJ/CPF do emitente", "Emitente", "Quantidade de notas", "Total de compras")
	for _, i := range b.meta.Summary.Issuers {
		purchases.row(taxID(i.TaxID), str(i.Name), strconv.Itoa(i.DocumentCount), number(&i.TotalAmount))
	}
	pdf, err := summaryPDF(b.meta, b.docs)
	if err != nil {
		return err
	}
	if err := b.add(summaryName(b.meta.Competence), pdf); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		t    *table
	}{{"documentos.csv", docs}, {"compras.csv", purchases}, {"itens.csv", items}, {"tributos.csv", taxes}, {"pendencias.csv", pending}, {"historico.csv", history}} {
		data, err := f.t.bytes()
		if err != nil {
			return err
		}
		if err := b.add(sheetsFolder+f.name, data); err != nil {
			return err
		}
	}
	// O manifesto é o último: descreve todos os outros arquivos.
	data, err := json.MarshalIndent(b.meta, "", "  ")
	if err != nil {
		return err
	}
	w, err := b.create("manifest.json")
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	return b.zip.Close()
}

// originals lista os arquivos recebidos com a nota, conferindo a integridade. Eles
// ficam guardados no NotaX e não vão no ZIP: a contabilidade não os usa.
func (b *builder) originals(d documents.Detail) ([]snapshotFile, error) {
	files, err := documents.OriginalFiles(b.ctx, b.tx, b.meta.Workspace.ID, d.ID)
	if err != nil {
		return nil, err
	}
	out := []snapshotFile{}
	for n, f := range files {
		r, err := b.files.Open(b.ctx, f.StorageKey)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(r, f.Size+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(data); !bytes.Equal(sum[:], f.SHA256) {
			return nil, fmt.Errorf("integridade do arquivo %s violada", f.ID)
		}
		name := d.ID.String()
		if d.AccessKey != nil {
			name = *d.AccessKey
		}
		if n > 0 {
			name += "-" + strconv.Itoa(n+1)
		}
		out = append(out, snapshotFile{ID: f.ID, Name: name + ".xml", Size: f.Size, SHA256: hex.EncodeToString(f.SHA256)})
	}
	return out, nil
}

func (b *builder) history(t *table, id identity.ID, key string) error {
	rows, err := b.tx.Query(b.ctx, `
		SELECT a.created_at, u.name, a.metadata->'changes' FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.workspace_id = $1 AND a.entity_id = $2 AND a.action = 'document.updated' ORDER BY a.id`, b.meta.Workspace.ID, id)
	if err != nil {
		return err
	}
	var at time.Time
	var name *string
	var changes map[string]documents.Change
	_, err = pgx.ForEachRow(rows, []any{&at, &name, &changes}, func() error {
		fields := make([]string, 0, len(changes))
		for f := range changes {
			fields = append(fields, f)
		}
		slices.Sort(fields)
		for _, f := range fields {
			from, to := str(changes[f].From), str(changes[f].To)
			switch f {
			case "notes":
				from, to = "", "(texto alterado)"
			case "reviewed":
				yes := map[string]string{"true": "Sim", "false": "Não"}
				from, to = yes[from], yes[to]
			case "issueDate":
				from, to = date(changes[f].From), date(changes[f].To)
			case "totalAmount":
				from, to = strings.Replace(from, ".", ",", 1), strings.Replace(to, ".", ",", 1)
			}
			t.row(at.In(manaus).Format("02/01/2006 15:04:05"), key, str(name), fieldLabel(f), from, to)
		}
		changes = nil
		return nil
	})
	return err
}

// table escreve CSV para planilhas brasileiras: ponto e vírgula, vírgula decimal e UTF-8 com BOM.
type table struct {
	buf bytes.Buffer
	csv *csv.Writer
}

func newTable(header ...string) *table {
	t := &table{}
	t.buf.WriteString("\ufeff")
	t.csv = csv.NewWriter(&t.buf)
	t.csv.Comma, t.csv.UseCRLF = ';', true
	t.row(header...)
	return t
}

func (t *table) row(cells ...string) {
	for i, c := range cells {
		cells[i] = safeCell(c)
	}
	_ = t.csv.Write(cells) // grava em memória; o erro é lido em bytes()
}

func (t *table) bytes() ([]byte, error) {
	t.csv.Flush()
	return t.buf.Bytes(), t.csv.Error()
}

// safeCell impede que um texto vindo de uma nota seja executado como fórmula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r\n", rune(s[0])) {
		return "'" + s
	}
	return s
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func integer(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

func number(d *decimal.Decimal) string {
	if d == nil {
		return ""
	}
	return strings.Replace(string(*d), ".", ",", 1)
}

func date(s *string) string {
	if s == nil {
		return ""
	}
	t, err := time.Parse(time.DateOnly, *s)
	if err != nil {
		return *s
	}
	return t.Format("02/01/2006")
}

// formatKey agrupa a chave: como número puro, planilhas perderiam dígitos.
func formatKey(k *string) string {
	if k == nil {
		return ""
	}
	return strings.Join(slices.Collect(func(yield func(string) bool) {
		for c := range slices.Chunk([]byte(*k), 4) {
			if !yield(string(c)) {
				return
			}
		}
	}), " ")
}

func taxID(id *string) string {
	switch s := str(id); len(s) {
	case 14:
		return s[:2] + "." + s[2:5] + "." + s[5:8] + "/" + s[8:12] + "-" + s[12:]
	case 11:
		return s[:3] + "." + s[3:6] + "." + s[6:9] + "-" + s[9:]
	default:
		return s
	}
}

var (
	sourceLabels  = map[string]string{"access_key": "Chave de acesso", "qr_code": "QR Code", "sefaz": "Consulta à SEFAZ", "xml": "Arquivo da nota"}
	fiscalLabels  = map[string]string{"unknown": "Não comprovada", "authorized": "Autorizada", "sefaz_page": "Autorizada segundo a SEFAZ", "cancelled": "Cancelada"}
	taxLabels     = map[string]string{"IBS_UF": "IBS estadual", "IBS_MUN": "IBS municipal"}
	paymentLabels = map[string]string{"01": "Dinheiro", "02": "Cheque", "03": "Cartão de crédito", "04": "Cartão de débito", "05": "Crédito loja",
		"10": "Vale alimentação", "11": "Vale refeição", "12": "Vale presente", "13": "Vale combustível", "15": "Boleto", "16": "Depósito", "17": "Pix",
		"18": "Transferência ou carteira digital", "19": "Fidelidade ou cashback", "90": "Sem pagamento", "99": "Outros"}
	pendingLabels = map[string]string{
		PendingData: "Sem os dados completos da nota", PendingTotal: "Valor total não informado", PendingIssueDate: "Data de emissão não informada",
		PendingManual: "Contém dados informados manualmente", PendingStatus: "Sem protocolo de autorização", PendingCancelled: "Nota cancelada, fora dos totais",
		documents.WarningItemsTotal: "Soma dos itens diferente do total declarado", documents.WarningNotice: "Com aviso na página da SEFAZ",
	}
)

func fieldLabel(f string) string {
	return label(map[string]string{"issueDate": "Data de emissão", "totalAmount": "Valor total", "issuerName": "Emitente", "notes": "Observações", "reviewed": "Revisada"}, f)
}

func label(m map[string]string, k string) string {
	if l, ok := m[k]; ok {
		return l
	}
	return k
}

// fiscalLabel distingue a autorização vista na página oficial da contida no arquivo da nota.
func fiscalLabel(d documents.Summary) string {
	if d.FiscalStatusSource != nil && *d.FiscalStatusSource == documents.StatusSourceSEFAZ {
		return *d.FiscalStatusSource
	}
	return d.FiscalStatus
}

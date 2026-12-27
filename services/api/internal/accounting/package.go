package accounting

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"hash/maphash"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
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

// blockSize é quantas notas ficam na memória por vez.
const blockSize = 200

// builder monta o pacote em blocos, para que o tamanho do mês não importe: o ZIP
// vai direto para o storage, e as planilhas, para arquivos temporários.
type builder struct {
	ctx      context.Context
	read     pgx.Tx // sempre o mesmo instante
	write    pgx.Tx
	files    storage.FileStorage
	render   chan struct{}
	progress func(ctx context.Context, done int) error
	pdf      PDFOptions
	meta     manifest
	listed   []documents.Summary // notas que cabem no PDF do resumo
	done     int
	zip      *zip.Writer
	stamp    zip.FileHeader // data comum a todos os arquivos
	seed     maphash.Seed
	names    map[uint64]struct{} // nomes já usados na pasta das notas
	index    *spool              // lista de arquivos do manifesto
	entries  int
	temps    []io.Closer
}

func (b *builder) close() {
	for _, t := range b.temps {
		_ = t.Close() // temporário: o conteúdo já foi copiado ou será descartado
	}
}

// spool acumula texto em disco para copiá-lo ao ZIP no final.
type spool struct {
	file storage.TempFile
	*bufio.Writer
}

func (b *builder) spool() (*spool, error) {
	f, err := b.files.Temp(b.ctx)
	if err != nil {
		return nil, err
	}
	b.temps = append(b.temps, f)
	return &spool{f, bufio.NewWriterSize(f, 64<<10)}, nil
}

func (s *spool) copyTo(w io.Writer) error {
	if err := s.Flush(); err != nil {
		return err
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err := io.Copy(w, s.file)
	return err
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
	return b.zip.CreateHeader(&zip.FileHeader{Name: b.path(path), Method: zip.Deflate, Modified: b.meta.GeneratedAt.In(manaus)})
}

func (b *builder) path(path string) string {
	return workspaceSlug(b.meta.Workspace.Name) + "/" + path
}

// list inclui o arquivo no manifesto.
func (b *builder) list(f manifestFile) error {
	data, err := json.MarshalIndent(f, "    ", "  ")
	if err != nil {
		return err
	}
	if b.entries++; b.entries > 1 {
		b.index.WriteString(",")
	}
	b.index.WriteString("\n    ")
	_, err = b.index.Write(data) // bufio guarda o primeiro erro e o repete aqui
	return err
}

// add grava um arquivo produzido por write, calculando tamanho e hash.
func (b *builder) add(path string, write func(io.Writer) error) error {
	w, err := b.create(path)
	if err != nil {
		return err
	}
	h, n := sha256.New(), &counter{}
	if err := write(io.MultiWriter(w, h, n)); err != nil {
		return err
	}
	return b.list(manifestFile{Path: path, Size: n.n, SHA256: hex.EncodeToString(h.Sum(nil))})
}

// packed é um arquivo já comprimido, pronto para entrar no ZIP.
type packed struct {
	manifestFile
	crc  uint32
	data []byte
}

// compressors reaproveita os compressores: cada um ocupa quase 1 MB. O conteúdo do PDF
// já vem comprimido, então o nível mais rápido basta.
var compressors = sync.Pool{New: func() any {
	w, err := flate.NewWriter(nil, flate.BestSpeed)
	if err != nil {
		panic(err) // impossível: o nível é válido
	}
	return w
}}

func pack(path string, data []byte) (packed, error) {
	sum := sha256.Sum256(data)
	p := packed{manifestFile: manifestFile{Path: path, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}, crc: crc32.ChecksumIEEE(data)}
	var out bytes.Buffer
	w := compressors.Get().(*flate.Writer)
	defer compressors.Put(w)
	w.Reset(&out)
	if _, err := w.Write(data); err != nil {
		return p, err
	}
	err := w.Close()
	p.data = out.Bytes()
	return p, err
}

func (b *builder) addPacked(p packed) error {
	h := b.stamp
	h.Name, h.Method, h.CRC32 = b.path(p.Path), zip.Deflate, p.crc
	h.CompressedSize64, h.UncompressedSize64 = uint64(len(p.data)), uint64(p.Size)
	w, err := b.zip.CreateRaw(&h)
	if err != nil {
		return err
	}
	if _, err := w.Write(p.data); err != nil {
		return err
	}
	return b.list(p.manifestFile)
}

type sheets struct{ docs, purchases, items, taxes, pending, history *table }

func (b *builder) build(out io.Writer) error {
	b.zip, b.seed, b.names = zip.NewWriter(out), maphash.MakeSeed(), map[uint64]struct{}{}
	// O próprio pacote zip converte a data; daqui só se aproveitam os campos dela.
	stamp := zip.FileHeader{Name: "x", Modified: b.meta.GeneratedAt.In(manaus)}
	if _, err := zip.NewWriter(io.Discard).CreateHeader(&stamp); err != nil {
		return err
	}
	b.stamp = zip.FileHeader{Modified: stamp.Modified, ModifiedDate: stamp.ModifiedDate, ModifiedTime: stamp.ModifiedTime, Extra: stamp.Extra, CreatorVersion: stamp.CreatorVersion, ReaderVersion: stamp.ReaderVersion}
	var err error
	if b.index, err = b.spool(); err != nil {
		return err
	}
	var t sheets
	for _, x := range []struct {
		to     **table
		header []string
	}{
		{&t.docs, []string{"Emissão", "Chave de acesso", "Número", "Série", "CNPJ/CPF do emitente", "Emitente", "Valor total", "Descontos",
			"Tributos aproximados", "Origem dos dados", "Situação fiscal", "Protocolo", "Revisada por", "Campos manuais", "Observações"}},
		{&t.purchases, []string{"CNPJ/CPF do emitente", "Emitente", "Quantidade de notas", "Total de compras"}},
		{&t.items, []string{"Chave de acesso", "Item", "Código", "GTIN", "Descrição", "NCM", "CEST", "CFOP", "Unidade", "Quantidade", "Valor unitário", "Valor bruto", "Desconto", "Compõe o total"}},
		{&t.taxes, []string{"Chave de acesso", "Item", "Tributo", "Situação tributária", "Base declarada", "Alíquota declarada (%)", "Valor declarado"}},
		{&t.pending, []string{"Emissão", "Chave de acesso", "Emitente", "Pendência"}},
		{&t.history, []string{"Data e hora (Manaus)", "Chave de acesso", "Usuário", "Campo", "Valor anterior", "Novo valor"}},
	} {
		s, err := b.spool()
		if err != nil {
			return err
		}
		*x.to = newTable(s, x.header...)
	}

	// O cursor guarda a ordem de emissão no PostgreSQL; aqui chega um bloco por vez.
	if _, err := b.read.Exec(b.ctx, `
		DECLARE package_notes NO SCROLL CURSOR FOR
		SELECT id FROM fiscal_documents WHERE workspace_id = $1 AND competence = $2 ORDER BY issue_date NULLS LAST, id`, b.meta.Workspace.ID, b.meta.Competence); err != nil {
		return err
	}
	for {
		rows, err := b.read.Query(b.ctx, fmt.Sprintf(`FETCH %d FROM package_notes`, blockSize))
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[identity.ID])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		if err := b.block(ids, t); err != nil {
			return err
		}
		if err := b.progress(b.ctx, b.done); err != nil {
			return err
		}
	}

	for _, i := range b.meta.Summary.Issuers {
		t.purchases.row(taxID(i.TaxID), str(i.Name), strconv.Itoa(i.DocumentCount), number(&i.TotalAmount))
	}
	pdf, err := summaryPDF(b.meta, b.listed)
	if err != nil {
		return err
	}
	if err := b.add(summaryName(b.meta.Competence), func(w io.Writer) error { _, err := w.Write(pdf); return err }); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		t    *table
	}{{"documentos.csv", t.docs}, {"compras.csv", t.purchases}, {"itens.csv", t.items}, {"tributos.csv", t.taxes}, {"pendencias.csv", t.pending}, {"historico.csv", t.history}} {
		if err := b.add(sheetsFolder+f.name, f.t.copyTo); err != nil {
			return err
		}
	}
	// O manifesto é o último: descreve todos os outros arquivos. A lista deles, que
	// pode ser enorme, é copiada do disco para dentro do JSON.
	b.meta.Files = []manifestFile{}
	data, err := json.MarshalIndent(b.meta, "", "  ")
	if err != nil {
		return err
	}
	head, ok := bytes.CutSuffix(data, []byte("]\n}"))
	if !ok {
		return errors.New("a lista de arquivos deve ser o último campo do manifesto")
	}
	w, err := b.create("manifest.json")
	if err != nil {
		return err
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	if err := b.index.copyTo(w); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\n  ]\n}"); err != nil {
		return err
	}
	return b.zip.Close()
}

// block lê, desenha e grava um bloco de notas. Só o desenho é paralelo: a ordem no
// pacote é sempre a de emissão.
func (b *builder) block(ids []identity.ID, t sheets) error {
	ws := b.meta.Workspace.ID
	docs, err := documents.Details(b.ctx, b.read, ws, ids)
	if err != nil {
		return err
	}
	if len(docs) != len(ids) {
		return errors.New("notas do bloco não encontradas")
	}
	originals, err := documents.OriginalFiles(b.ctx, b.read, ws, ids)
	if err != nil {
		return err
	}
	keys := make(map[identity.ID]string, len(docs))
	names, out, errs := make([]string, len(docs)), make([]renderedNote, len(docs)), make([]error, len(docs))
	for i, d := range docs {
		keys[d.ID], names[i] = formatKey(d.AccessKey), b.unique(NoteName(d.Summary))+".pdf"
	}
	var wg sync.WaitGroup
	for i := range docs {
		b.render <- struct{}{}
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil { // uma nota não pode derrubar o processo
					errs[i] = fmt.Errorf("panic ao gerar a nota %s: %v", docs[i].ID, r)
				}
				<-b.render
			}()
			out[i], errs[i] = b.renderNote(docs[i], names[i], originals[docs[i].ID])
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}

	for i, d := range docs {
		key := keys[d.ID]
		manual := make([]string, len(d.ManualFields))
		for i, f := range d.ManualFields {
			manual[i] = fieldLabel(f)
		}
		t.docs.row(date(d.IssueDate), key, integer(d.Number), integer(d.Series), taxID(d.IssuerTaxID), str(d.IssuerName), number(d.TotalAmount), number(d.DiscountAmount),
			number(d.ApproxTaxesAmount), label(sourceLabels, d.DataSource), label(fiscalLabels, fiscalLabel(d.Summary)), str(d.AuthorizationProtocol), str(d.ReviewedByName),
			strings.Join(manual, ", "), str(d.Notes))
		for _, x := range d.Items {
			pos := strconv.Itoa(x.Position)
			t.items.row(key, pos, x.Code, str(x.GTIN), x.Description, str(x.NCM), str(x.CEST), str(x.CFOP), x.Unit, number(&x.Quantity), number(&x.UnitPrice),
				number(&x.GrossAmount), number(x.DiscountAmount), map[bool]string{true: "Sim", false: "Não"}[x.IncludedInTotal])
			for _, y := range x.Taxes {
				t.taxes.row(key, pos, label(taxLabels, y.Tax), str(y.SituationCode), number(y.BaseAmount), number(y.Rate), number(y.Amount))
			}
		}
		for _, code := range pendencies(d.Summary) {
			t.pending.row(date(d.IssueDate), key, str(d.IssuerName), label(pendingLabels, code))
		}
		for _, p := range out[i].pdfs {
			if err := b.addPacked(p); err != nil {
				return err
			}
		}
		if len(b.listed) < maxPDFNotes {
			b.listed = append(b.listed, d.Summary)
		}
	}
	if err := b.history(t.history, ids, keys); err != nil {
		return err
	}
	start := b.done
	b.done += len(docs)
	_, err = b.write.CopyFrom(b.ctx, pgx.Identifier{"accounting_package_documents"},
		[]string{"id", "workspace_id", "package_id", "document_id", "document_version", "position", "snapshot"},
		pgx.CopyFromSlice(len(docs), func(i int) ([]any, error) {
			return []any{identity.New().String(), ws.String(), b.meta.PackageID.String(), docs[i].ID.String(), docs[i].Version, start + i + 1, out[i].snapshot}, nil
		}))
	return err
}

type renderedNote struct {
	pdfs     []packed
	snapshot json.RawMessage
}

// renderNote faz o trabalho pesado de uma nota. Roda em paralelo: não usa as transações nem o ZIP.
func (b *builder) renderNote(d documents.Detail, name string, originals []documents.File) (out renderedNote, err error) {
	pdf, err := NotePDF(d, b.pdf, b.meta.GeneratedAt)
	if err != nil {
		return out, err
	}
	p, err := pack(notesFolder+name, pdf)
	if err != nil {
		return out, err
	}
	out.pdfs = append(out.pdfs, p)
	if HasSEFAZLayout(d) {
		if pdf, err = SEFAZPDF(d, b.pdf, b.meta.GeneratedAt); err != nil {
			return out, err
		}
		if p, err = pack(notesFolder+sefazFolder+name, pdf); err != nil {
			return out, err
		}
		out.pdfs = append(out.pdfs, p)
	}
	files, err := b.originals(d, originals)
	if err != nil {
		return out, err
	}
	out.snapshot, err = json.Marshal(snapshot{Document: d, Pending: pendencies(d.Summary), Files: files})
	return out, err
}

// originals lista os arquivos recebidos com a nota, conferindo a integridade. Eles
// ficam guardados no NotaX e não vão no ZIP: a contabilidade não os usa.
func (b *builder) originals(d documents.Detail, files []documents.File) ([]snapshotFile, error) {
	out := []snapshotFile{}
	for n, f := range files {
		r, err := b.files.Open(b.ctx, f.StorageKey)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		_, err = io.Copy(h, io.LimitReader(r, f.Size+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(h.Sum(nil), f.SHA256) {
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

func (b *builder) history(t *table, ids []identity.ID, keys map[identity.ID]string) error {
	rows, err := b.read.Query(b.ctx, `
		SELECT a.entity_id, a.created_at, u.name, a.metadata->'changes' FROM audit_logs a LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.workspace_id = $1 AND a.entity_id = ANY($2::text[]) AND a.action = 'document.updated' ORDER BY array_position($2::text[], a.entity_id::text), a.id`, b.meta.Workspace.ID, ids)
	if err != nil {
		return err
	}
	var id identity.ID
	var at time.Time
	var name *string
	var changes map[string]documents.Change
	_, err = pgx.ForEachRow(rows, []any{&id, &at, &name, &changes}, func() error {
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
			t.row(at.In(manaus).Format("02/01/2006 15:04:05"), keys[id], str(name), fieldLabel(f), from, to)
		}
		changes = nil
		return nil
	})
	return err
}

// table escreve CSV para planilhas brasileiras: ponto e vírgula, vírgula decimal e UTF-8 com BOM.
type table struct {
	out *spool
	csv *csv.Writer
}

func newTable(out *spool, header ...string) *table {
	t := &table{out: out, csv: csv.NewWriter(out)}
	out.WriteString("\ufeff")
	t.csv.Comma, t.csv.UseCRLF = ';', true
	t.row(header...)
	return t
}

func (t *table) row(cells ...string) {
	for i, c := range cells {
		cells[i] = safeCell(c)
	}
	_ = t.csv.Write(cells) // o escritor guarda o primeiro erro, lido em copyTo
}

func (t *table) copyTo(w io.Writer) error {
	t.csv.Flush()
	if err := t.csv.Error(); err != nil {
		return err
	}
	return t.out.copyTo(w)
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
	fiscalLabels  = map[string]string{"unknown": "Não comprovada", "authorized": "Autorizada segundo o arquivo, sem assinatura conferida", "authorized_signed": "Autorizada segundo o arquivo, com assinatura conferida", "sefaz_page": "Autorizada segundo a SEFAZ", "cancelled": "Cancelada"}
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
	if d.FiscalStatus == documents.FiscalAuthorized && d.SignatureVerified {
		return "authorized_signed"
	}
	return d.FiscalStatus
}

package accounting

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"notax/api/internal/core/apperr"
)

// Format escolhe quais PDF das notas vão no ZIP baixado. O pacote guardado tem
// sempre os dois e não muda: um download parcial é uma cópia sem os outros.
type Format string

const (
	FormatBoth  Format = "both"
	FormatNotaX Format = "notax"
	FormatSEFAZ Format = "sefaz"
)

func ParseFormat(s string) (Format, error) {
	switch f := Format(s); f {
	case "":
		return FormatBoth, nil
	case FormatBoth, FormatNotaX, FormatSEFAZ:
		return f, nil
	}
	return "", apperr.Validation(map[string]string{"format": "Use both, notax ou sefaz."})
}

func (f Format) fileName(name string) string {
	if f == FormatBoth {
		return name
	}
	return strings.TrimSuffix(name, ".zip") + "_layout-" + string(f) + ".zip"
}

// exportPath devolve o caminho do arquivo na cópia, ou "" se ele fica de fora. No
// formato da SEFAZ, uma nota sem esse layout (sem itens) mantém o PDF do NotaX:
// nenhuma nota some da entrega.
func (f Format) exportPath(path string, has func(string) bool) string {
	sefaz, isSEFAZ := strings.CutPrefix(path, notesFolder+sefazFolder)
	switch {
	case f == FormatNotaX && isSEFAZ:
		return ""
	case f == FormatSEFAZ && isSEFAZ:
		return notesFolder + sefaz
	case f == FormatSEFAZ && strings.HasPrefix(path, notesFolder) && has(notesFolder+sefazFolder+strings.TrimPrefix(path, notesFolder)):
		return ""
	}
	return path
}

// export copia o ZIP sem recomprimir e refaz o manifesto com os arquivos que ficaram.
func (f Format) export(in *zip.Reader, out io.Writer) error {
	paths, set := make([]string, len(in.File)), make(map[string]bool, len(in.File))
	for i, file := range in.File {
		_, paths[i], _ = strings.Cut(file.Name, "/") // sem a pasta do workspace
		set[paths[i]] = true
	}
	has := func(path string) bool { return set[path] }
	w := zip.NewWriter(out)
	for i, file := range in.File {
		root := strings.TrimSuffix(file.Name, paths[i])
		if paths[i] == "manifest.json" {
			if err := f.manifest(file, w, has); err != nil {
				return err
			}
			continue
		}
		to := f.exportPath(paths[i], has)
		if to == "" {
			continue
		}
		header := file.FileHeader
		header.Name = root + to
		raw, err := file.OpenRaw()
		if err != nil {
			return err
		}
		dst, err := w.CreateRaw(&header)
		if err != nil {
			return err
		}
		if _, err := io.Copy(dst, raw); err != nil {
			return err
		}
	}
	return w.Close()
}

func (f Format) manifest(file *zip.File, w *zip.Writer, has func(string) bool) error {
	r, err := file.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	var m manifest
	if err := json.NewDecoder(r).Decode(&m); err != nil {
		return err
	}
	kept := []manifestFile{}
	for _, x := range m.Files {
		if x.Path = f.exportPath(x.Path, has); x.Path != "" {
			kept = append(kept, x)
		}
	}
	m.Files = kept
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dst, err := w.CreateHeader(&zip.FileHeader{Name: file.Name, Method: zip.Deflate, Modified: file.Modified})
	if err != nil {
		return err
	}
	_, err = dst.Write(data)
	return err
}

// open devolve a cópia no formato pedido e o tamanho dela. A primeira passada só
// mede: um erro aparece antes de a resposta começar. Assume o fechamento de file.
func (f Format) open(file io.ReadCloser, size int64) (io.ReadCloser, int64, error) {
	if f == FormatBoth {
		return file, size, nil
	}
	at, ok := file.(io.ReaderAt)
	if !ok {
		return nil, 0, errors.Join(errors.New("o storage não permite leitura parcial"), file.Close())
	}
	in, err := zip.NewReader(at, size)
	if err != nil {
		return nil, 0, errors.Join(err, file.Close())
	}
	if f == FormatSEFAZ && !slices.ContainsFunc(in.File, func(x *zip.File) bool { return strings.Contains(x.Name, "/"+notesFolder+sefazFolder) }) {
		file.Close()
		return nil, 0, apperr.New(apperr.KindUnprocessable, "LAYOUT_UNAVAILABLE", "Este pacote não tem PDF no layout da SEFAZ. Se ele é antigo, reabra e feche o mês para gerar um novo.")
	}
	n := &counter{}
	if err := f.export(in, n); err != nil {
		return nil, 0, errors.Join(err, file.Close())
	}
	r, w := io.Pipe()
	go func() {
		w.CloseWithError(errors.Join(f.export(in, w), file.Close()))
	}()
	return r, n.n, nil
}

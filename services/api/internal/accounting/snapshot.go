package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/core/apperr"
	"notax/api/internal/core/identity"
	"notax/api/internal/documents"
	"notax/api/internal/infrastructure/httpx"
)

// snapshot é a nota como estava no fechamento, gravada junto com o pacote.
type snapshot struct {
	Document documents.Detail `json:"document"`
	Pending  []string         `json:"pending"`
	Files    []snapshotFile   `json:"files"`
}

type snapshotFile struct {
	ID     identity.ID `json:"id"`
	Name   string      `json:"name"`
	Size   int64       `json:"size"`
	SHA256 string      `json:"sha256"`
}

// PackageFile é um XML original contido em um pacote.
type PackageFile struct {
	ID         identity.ID `json:"id"`
	DocumentID identity.ID `json:"documentId"`
	Name       string      `json:"name"`
	Size       int64       `json:"size"`
	SHA256     string      `json:"sha256"`
}

// As funções abaixo leem um pacote sem verificar permissões: quem chama já
// decidiu que o leitor tem acesso a ele.

// FindPackage localiza um pacote do workspace.
func (s *Service) FindPackage(ctx context.Context, ws, id identity.ID) (Package, error) {
	return s.getPackage(ctx, ws, id)
}

// PackageDocuments lista as notas do pacote na ordem de emissão.
func (s *Service) PackageDocuments(ctx context.Context, ws, id identity.ID, page httpx.Page) (httpx.List[json.RawMessage], error) {
	type row struct {
		ID   identity.ID
		Data json.RawMessage
	}
	out := httpx.List[json.RawMessage]{Items: []json.RawMessage{}}
	rows, err := s.pool.Query(ctx, `
		SELECT document_id, (snapshot->'document') - '{parties,items,payments,notes,version}'::text[] || jsonb_build_object('pending', snapshot->'pending')
		FROM accounting_package_documents
		WHERE workspace_id = $1 AND package_id = $2 AND ($3::text = '' OR position > (
			SELECT position FROM accounting_package_documents WHERE workspace_id = $1 AND package_id = $2 AND document_id = $3::text))
		ORDER BY position LIMIT $4`, ws, id, page.Cursor, page.Limit+1)
	if err != nil {
		return out, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		return out, err
	}
	list := httpx.NewList(items, page, func(r row) identity.ID { return r.ID })
	for _, r := range list.Items {
		out.Items = append(out.Items, r.Data)
	}
	out.NextCursor = list.NextCursor
	return out, nil
}

// PackageDocument devolve uma nota completa do pacote.
func (s *Service) PackageDocument(ctx context.Context, ws, id, documentID identity.ID) (json.RawMessage, error) {
	var data json.RawMessage
	err := s.pool.QueryRow(ctx, `
		SELECT (snapshot->'document') || jsonb_build_object('lookupUrl', NULL, 'pending', snapshot->'pending', 'files', snapshot->'files')
		FROM accounting_package_documents WHERE workspace_id = $1 AND package_id = $2 AND document_id = $3`, ws, id, documentID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound()
	}
	return data, err
}

const fileSelect = `
	SELECT f->>'id', d.document_id, f->>'name', (f->>'size')::bigint, f->>'sha256'
	FROM accounting_package_documents d CROSS JOIN LATERAL jsonb_array_elements(d.snapshot->'files') f
	WHERE d.workspace_id = $1 AND d.package_id = $2 `

func (s *Service) PackageFiles(ctx context.Context, ws, id identity.ID, page httpx.Page) (httpx.List[PackageFile], error) {
	rows, err := s.pool.Query(ctx, fileSelect+`AND ($3::text = '' OR (f->>'id') COLLATE "C" > $3::text) ORDER BY (f->>'id') COLLATE "C" LIMIT $4`, ws, id, page.Cursor, page.Limit+1)
	if err != nil {
		return httpx.List[PackageFile]{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PackageFile])
	return httpx.NewList(items, page, func(f PackageFile) identity.ID { return f.ID }), err
}

// OpenPackageFile devolve o XML após conferir o hash registrado no fechamento.
func (s *Service) OpenPackageFile(ctx context.Context, ws, id, fileID identity.ID) (PackageFile, []byte, error) {
	var key string
	var documentID identity.ID
	err := s.pool.QueryRow(ctx, `SELECT storage_key, document_id FROM fiscal_files WHERE workspace_id = $1 AND id = $2`, ws, fileID).Scan(&key, &documentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PackageFile{}, nil, apperr.NotFound()
	}
	if err != nil {
		return PackageFile{}, nil, err
	}
	rows, err := s.pool.Query(ctx, fileSelect+`AND d.document_id = $3 AND f->>'id' = $4::text`, ws, id, documentID, fileID)
	if err != nil {
		return PackageFile{}, nil, err
	}
	f, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[PackageFile])
	if errors.Is(err, pgx.ErrNoRows) {
		return f, nil, apperr.NotFound()
	}
	if err != nil {
		return f, nil, err
	}
	r, err := s.files.Open(ctx, key)
	if err != nil {
		return f, nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, f.Size+1))
	if err != nil {
		return f, nil, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != f.SHA256 {
		return f, nil, fmt.Errorf("integridade do arquivo %s violada", f.ID)
	}
	return f, data, nil
}

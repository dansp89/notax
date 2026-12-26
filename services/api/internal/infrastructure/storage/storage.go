// Package storage guarda arquivos fiscais fora do alcance público.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
)

type FileStorage interface {
	Put(ctx context.Context, key string, r io.Reader) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// Local grava em um diretório. os.Root impede que qualquer chave saia dele,
// inclusive por meio de links simbólicos.
type Local struct{ root *os.Root }

func OpenLocal(dir string) (*Local, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("abrir FILES_DIR: %w", err)
	}
	return &Local{root}, nil
}

func (l *Local) Close() error { return l.root.Close() }

// Put nunca sobrescreve: os originais são imutáveis. O arquivo só recebe o nome
// final depois de gravado em disco.
func (l *Local) Put(_ context.Context, key string, r io.Reader) (err error) {
	if err := l.root.MkdirAll(path.Dir(key), 0o700); err != nil {
		return err
	}
	tmp := key + ".tmp"
	f, err := l.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, l.root.Remove(tmp))
		}
	}()
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if _, statErr := l.root.Lstat(key); statErr == nil {
		return os.ErrExist
	}
	if err = l.root.Rename(tmp, key); err != nil {
		return err
	}
	dir, err := l.root.Open(path.Dir(key))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func (l *Local) Open(_ context.Context, key string) (io.ReadCloser, error) { return l.root.Open(key) }

func (l *Local) Delete(_ context.Context, key string) error { return l.root.Remove(key) }

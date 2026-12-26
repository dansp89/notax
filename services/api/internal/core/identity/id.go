// Package identity define o identificador ULID usado por todas as entidades.
package identity

import (
	"crypto/rand"
	"database/sql/driver"
	"errors"

	"github.com/oklog/ulid/v2"
)

// ID é um ULID em sua forma textual canônica (26 caracteres maiúsculos).
type ID string

var ErrInvalid = errors.New("ULID inválido")

func New() ID {
	return ID(ulid.MustNew(ulid.Now(), rand.Reader).String())
}

// Parse aceita somente a forma canônica, para que cada entidade tenha uma única representação.
func Parse(s string) (ID, error) {
	u, err := ulid.ParseStrict(s)
	if err != nil || u.String() != s {
		return "", ErrInvalid
	}
	return ID(s), nil
}

func (id ID) String() string { return string(id) }

func (id ID) Value() (driver.Value, error) { return string(id), nil }

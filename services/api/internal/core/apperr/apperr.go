// Package apperr define os erros tipados que a aplicação pode expor.
package apperr

import "time"

type Kind int

const (
	KindInvalid Kind = iota + 1
	KindUnauthenticated
	KindForbidden
	KindNotFound
	KindConflict
	KindUnprocessable
	KindRateLimited
	KindMethodNotAllowed
)

// Error é seguro para exibição ao cliente. Qualquer outro erro é tratado como interno.
type Error struct {
	Kind       Kind
	Code       string
	Message    string
	Fields     map[string]string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

func Validation(fields map[string]string) *Error {
	return &Error{Kind: KindInvalid, Code: "VALIDATION_FAILED", Message: "Verifique os campos informados.", Fields: fields}
}

func NotFound() *Error {
	return New(KindNotFound, "NOT_FOUND", "Recurso não encontrado.")
}

func Forbidden() *Error {
	return New(KindForbidden, "FORBIDDEN", "Você não tem permissão para esta operação.")
}

func Unauthenticated() *Error {
	return New(KindUnauthenticated, "UNAUTHENTICATED", "Entre na sua conta para continuar.")
}

func RateLimited(after time.Duration) *Error {
	e := New(KindRateLimited, "RATE_LIMITED", "Muitas tentativas. Aguarde e tente novamente.")
	e.RetryAfter = after
	return e
}

package errors

import (
	"errors"
	"fmt"
)

// Code identifica el tipo de error de dominio para mapear a HTTP.
type Code string

const (
	CodeInvalid       Code = "invalid_argument"
	CodeNotFound      Code = "not_found"
	CodeUnauthorized  Code = "unauthorized"
	CodeForbidden     Code = "forbidden"
	CodeConflict      Code = "conflict"
	CodeRateLimited   Code = "rate_limited"
	CodeUnavailable   Code = "unavailable"
	CodeInternal      Code = "internal"
	CodeInsufficient  Code = "insufficient_funds"
	CodePrecondition  Code = "precondition_failed"
)

type AppError struct {
	Code    Code
	Message string
	Cause   error
	Fields  map[string]string
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error { return e.Cause }

func New(code Code, msg string) *AppError {
	return &AppError{Code: code, Message: msg}
}

func Wrap(code Code, msg string, cause error) *AppError {
	return &AppError{Code: code, Message: msg, Cause: cause}
}

func WithField(err *AppError, key, value string) *AppError {
	if err.Fields == nil {
		err.Fields = map[string]string{}
	}
	err.Fields[key] = value
	return err
}

func As(err error) (*AppError, bool) {
	var ae *AppError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}

// IsNotFound — true si el error es (o envuelve) un not_found. Lo usan los
// dispatchers que prueban varios juegos: si el primero responde not_found,
// caemos al siguiente; cualquier otro error se propaga al cliente.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	if ae, ok := As(err); ok {
		return ae.Code == CodeNotFound
	}
	return false
}

// Atajos comunes
func Invalid(msg string) *AppError      { return New(CodeInvalid, msg) }
func NotFound(msg string) *AppError     { return New(CodeNotFound, msg) }
func Unauthorized(msg string) *AppError { return New(CodeUnauthorized, msg) }
func Forbidden(msg string) *AppError    { return New(CodeForbidden, msg) }
func Conflict(msg string) *AppError     { return New(CodeConflict, msg) }
func Internal(msg string) *AppError     { return New(CodeInternal, msg) }
func Insufficient(msg string) *AppError { return New(CodeInsufficient, msg) }
func Precondition(msg string) *AppError { return New(CodePrecondition, msg) }

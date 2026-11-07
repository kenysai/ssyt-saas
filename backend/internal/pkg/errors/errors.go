package errors

import (
	"errors"
	"fmt"
	"net/http"
)

// AppError is an error the client is told about: an HTTP status, a stable machine code the frontend translates
// (errors.<CODE>), a message (Chinese, the same text as zh.json; the fallback when the frontend has no
// translation) and optional details (field names, limits, the values the message names).
type AppError struct {
	Status  int // HTTP status; 0 = derived from Code (the few literal AppErrors that predate Def)
	Code    string
	Message string
	Details any
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// Is makes errors.Is match by code, so a copy made by With is still recognised as its sentinel.
func (e *AppError) Is(target error) bool {
	t, ok := target.(*AppError)
	return ok && e.Code != "" && t.Code == e.Code
}

func New(code, message string) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
	}
}

func Wrap(code, message string, err error) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Err:     err,
	}
}

// WithDetails sets the details of e itself. Never use it on a sentinel made by Def: use With, which copies.
func WithDetails(e *AppError, details any) *AppError {
	e.Details = details
	return e
}

func Is(err error, target error) bool {
	return errors.Is(err, target)
}

func As(err error, target any) bool {
	return errors.As(err, target)
}

// NotReady means a required service dependency failed its readiness probe.
var NotReady = Def(http.StatusServiceUnavailable, "NOT_READY", "服务依赖暂不可用")

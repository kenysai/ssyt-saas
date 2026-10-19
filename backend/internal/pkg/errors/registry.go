package errors

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"sort"
	"strings"
	"sync"

	"go.uber.org/zap"
)

var (
	registryMu sync.Mutex
	registry   = map[string]*AppError{}
)

// Def defines a sentinel error with its HTTP status, its stable code and its Chinese message (the same text as the
// frontend's zh.json errors.<CODE>; a {{name}} in it is filled in by With). It is meant for package-level vars:
// every code exists once, so a second Def of the same code panics while the program starts.
func Def(status int, code, message string) *AppError {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[code]; dup {
		panic(fmt.Sprintf("errors.Def: code %s is defined twice", code))
	}
	e := &AppError{Status: status, Code: code, Message: message}
	registry[code] = e
	return e
}

// Registered lists every error defined with Def so far, by code.
func Registered() []*AppError {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]*AppError, 0, len(registry))
	for _, e := range registry {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// HTTPStatus is the status the error is answered with.
func (e *AppError) HTTPStatus() int {
	if e.Status != 0 {
		return e.Status
	}
	return statusOfCode(e.Code)
}

// With returns a copy of e carrying details (key, value, key, value, ...), each also filled into the message's
// {{key}}. The sentinel itself never changes; errors.Is still matches the copy against it.
func (e *AppError) With(kv ...any) *AppError {
	cp := *e
	details := map[string]any{}
	if m, ok := e.Details.(map[string]any); ok {
		maps.Copy(details, m)
	}
	for i := 0; i+1 < len(kv); i += 2 {
		key := fmt.Sprint(kv[i])
		details[key] = kv[i+1]
		cp.Message = strings.ReplaceAll(cp.Message, "{{"+key+"}}", fmt.Sprint(kv[i+1]))
	}
	cp.Details = details
	return &cp
}

// RowError is how a failed row of an import is reported: the error's code, message and details when it is an
// AppError; otherwise (a database or other internal error) it is logged and the row only says it failed.
func RowError(err error) (code, message string, details map[string]any) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		d, _ := appErr.Details.(map[string]any)
		return appErr.Code, appErr.Message, d
	}
	zap.L().Error("import row failed", zap.Error(err))
	return ImportRowFailed.Code, ImportRowFailed.Message, nil
}

// statusOfCode is the status of the generic codes, for AppErrors made without a status.
func statusOfCode(code string) int {
	switch code {
	case ErrBadRequest, ErrValidation, ErrInvalidInput:
		return http.StatusBadRequest
	case ErrUnauthorized, ErrInvalidToken, ErrTokenExpired, ErrInvalidCreds:
		return http.StatusUnauthorized
	case ErrForbidden:
		return http.StatusForbidden
	case ErrNotFound:
		return http.StatusNotFound
	case ErrConflict, ErrDuplicate:
		return http.StatusConflict
	case ErrTooManyReq:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

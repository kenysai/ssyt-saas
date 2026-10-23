package typesafe

import (
	"errors"
	"fmt"
)

// The failure classes of a TypeSafe call. Test with errors.Is; the error returned by the client never carries the
// request (state) or the response body, so it is safe to log, but still not to hand to a browser as it is.
var (
	// ErrNotConfigured: no API key is set. Callers fall back without calling.
	ErrNotConfigured = errors.New("typesafe: not configured (no API key)")
	// ErrTimeout: the request did not finish within the per-attempt timeout (TYPESAFE_TIMEOUT_SECONDS) or the
	// caller's own deadline.
	ErrTimeout = errors.New("typesafe: timeout")
	// ErrRateLimited: HTTP 429 and the retries ran out.
	ErrRateLimited = errors.New("typesafe: rate limited")
	// ErrOverloaded: HTTP 529 (TypeSafe is overloaded) and the retries ran out.
	ErrOverloaded = errors.New("typesafe: overloaded")
	// ErrTooLarge: the request is over the model's context (400 max_tokens_exceeded) or the 32 MiB body limit (413).
	// Retrying the same request cannot help: shorten the state.
	ErrTooLarge = errors.New("typesafe: request too large")
	// ErrBadRequest: the request was refused as invalid (400, 415, 422) or failed the client's own validation
	// before it was sent. A programming error, not a service state.
	ErrBadRequest = errors.New("typesafe: bad request")
	// ErrUnauthorized: HTTP 401, the API key is missing or wrong. A deployment error, not worth retrying.
	ErrUnauthorized = errors.New("typesafe: unauthorized (check TYPESAFE_API_KEY)")
	// ErrBadResponse: a 200 whose body is not what the API contract promises: not JSON, a missing or wrong-typed
	// answer, a probability outside 0..1, a choice that was not offered, an oversized body.
	ErrBadResponse = errors.New("typesafe: bad response")
	// ErrUnavailable: the service could not be reached or answered 5xx (other than 529) and the retries ran out.
	ErrUnavailable = errors.New("typesafe: service unavailable")
)

// Error is what Ask returns for every failure: Kind is one of the sentinels above (errors.Is matches it).
type Error struct {
	Kind     error
	Status   int    // HTTP status, 0 when there was none (network error, timeout, local validation)
	Attempts int    // requests sent
	Detail   string // short, content-free note: field path of a 422, "body over 2 MiB", ...
}

func (e *Error) Error() string {
	s := e.Kind.Error()
	if e.Status != 0 {
		s += fmt.Sprintf(" (HTTP %d)", e.Status)
	}
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	return s
}

func (e *Error) Unwrap() error { return e.Kind }

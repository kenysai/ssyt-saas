package errors

const (
	// General
	ErrInternal      = "INTERNAL_ERROR"
	ErrNotFound      = "NOT_FOUND"
	ErrBadRequest    = "BAD_REQUEST"
	ErrUnauthorized  = "UNAUTHORIZED"
	ErrForbidden     = "FORBIDDEN"
	ErrConflict      = "CONFLICT"
	ErrTooManyReq    = "TOO_MANY_REQUESTS"

	// Validation
	ErrValidation    = "VALIDATION_ERROR"
	ErrInvalidInput  = "INVALID_INPUT"

	// Database
	ErrDatabase      = "DATABASE_ERROR"
	ErrDuplicate     = "DUPLICATE_ENTRY"
	ErrForeignKey    = "FOREIGN_KEY_VIOLATION"

	// Auth
	ErrInvalidToken  = "INVALID_TOKEN"
	ErrTokenExpired  = "TOKEN_EXPIRED"
	ErrInvalidCreds  = "INVALID_CREDENTIALS"
)

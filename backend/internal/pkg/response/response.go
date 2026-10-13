package response

import (
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Response struct {
	Success bool        `json:"success"`
	Data    any         `json:"data,omitempty"`
	Error   *ErrorInfo  `json:"error,omitempty"`
}

type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{
		Success: true,
		Data:    data,
	})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Response{
		Success: true,
		Data:    data,
	})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func BadRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrBadRequest,
			Message: message,
		},
	})
}

func Unauthorized(c *gin.Context, message string) {
	c.JSON(http.StatusUnauthorized, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrUnauthorized,
			Message: message,
		},
	})
}

func Forbidden(c *gin.Context, message string) {
	c.JSON(http.StatusForbidden, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrForbidden,
			Message: message,
		},
	})
}

func NotFound(c *gin.Context, message string) {
	c.JSON(http.StatusNotFound, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrNotFound,
			Message: message,
		},
	})
}

func Conflict(c *gin.Context, message string) {
	c.JSON(http.StatusConflict, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrConflict,
			Message: message,
		},
	})
}

func Gone(c *gin.Context, message string) {
	c.JSON(http.StatusGone, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    "GONE",
			Message: message,
		},
	})
}

func PayloadTooLarge(c *gin.Context, message string) {
	c.JSON(http.StatusRequestEntityTooLarge, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    "PAYLOAD_TOO_LARGE",
			Message: message,
		},
	})
}

func InternalError(c *gin.Context, message string) {
	c.JSON(http.StatusInternalServerError, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrInternal,
			Message: message,
		},
	})
}

// Fail answers with an explicit status and a module-specific, stable machine code (for example
// RECRUIT_PHONE_TAKEN) that the frontend maps to its own translated message.
func Fail(c *gin.Context, status int, code, message string, details any) {
	c.JSON(status, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func AppError(c *gin.Context, err *errors.AppError) {
	status := mapCodeToStatus(err.Code)
	c.JSON(status, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    err.Code,
			Message: err.Message,
			Details: err.Details,
		},
	})
}

func ValidationError(c *gin.Context, details any) {
	c.JSON(http.StatusBadRequest, Response{
		Success: false,
		Error: &ErrorInfo{
			Code:    errors.ErrValidation,
			Message: "Validation failed",
			Details: details,
		},
	})
}

func mapCodeToStatus(code string) int {
	switch code {
	case errors.ErrBadRequest, errors.ErrValidation, errors.ErrInvalidInput:
		return http.StatusBadRequest
	case errors.ErrUnauthorized, errors.ErrInvalidToken, errors.ErrTokenExpired, errors.ErrInvalidCreds:
		return http.StatusUnauthorized
	case errors.ErrForbidden:
		return http.StatusForbidden
	case errors.ErrNotFound:
		return http.StatusNotFound
	case errors.ErrConflict, errors.ErrDuplicate:
		return http.StatusConflict
	case errors.ErrTooManyReq:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// Error handles generic errors. Non-AppError errors are logged server-side and
// answered with a generic message so SQL/constraint details never reach clients.
func Error(c *gin.Context, err error) {
	if appErr, ok := err.(*errors.AppError); ok {
		AppError(c, appErr)
		return
	}
	fields := []zap.Field{zap.String("path", c.FullPath()), zap.Error(err)}
	if c.Request != nil {
		fields = append(fields, zap.String("method", c.Request.Method))
	}
	zap.L().Error("unhandled error", fields...)
	InternalError(c, "internal server error")
}

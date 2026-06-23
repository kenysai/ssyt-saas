package validation

import (
	"reflect"
	"regexp"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/errors"
)

type Validator struct {
	errors []FieldError
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func New() *Validator {
	return &Validator{errors: make([]FieldError, 0)}
}

func (v *Validator) Required(field, value string) *Validator {
	if strings.TrimSpace(value) == "" {
		v.errors = append(v.errors, FieldError{
			Field:   field,
			Message: "This field is required",
		})
	}
	return v
}

func (v *Validator) Email(field, value string) *Validator {
	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`)
	if value != "" && !emailRegex.MatchString(value) {
		v.errors = append(v.errors, FieldError{
			Field:   field,
			Message: "Invalid email format",
		})
	}
	return v
}

func (v *Validator) MinLength(field, value string, min int) *Validator {
	if len(value) < min {
		v.errors = append(v.errors, FieldError{
			Field:   field,
			Message: "Minimum length is " + string(rune(min)),
		})
	}
	return v
}

func (v *Validator) MaxLength(field, value string, max int) *Validator {
	if len(value) > max {
		v.errors = append(v.errors, FieldError{
			Field:   field,
			Message: "Maximum length is " + string(rune(max)),
		})
	}
	return v
}

func (v *Validator) In(field, value string, allowed []string) *Validator {
	for _, a := range allowed {
		if value == a {
			return v
		}
	}
	v.errors = append(v.errors, FieldError{
		Field:   field,
		Message: "Invalid value",
	})
	return v
}

func (v *Validator) NotEmpty(field string, slice any) *Validator {
	val := reflect.ValueOf(slice)
	if val.Len() == 0 {
		v.errors = append(v.errors, FieldError{
			Field:   field,
			Message: "At least one item is required",
		})
	}
	return v
}

func (v *Validator) Valid() bool {
	return len(v.errors) == 0
}

func (v *Validator) Errors() []FieldError {
	return v.errors
}

func (v *Validator) ToError() *errors.AppError {
	if v.Valid() {
		return nil
	}
	return errors.WithDetails(
		errors.New(errors.ErrValidation, "Validation failed"),
		v.errors,
	)
}

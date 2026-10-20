package response

import (
	"encoding/json"
	stderrors "errors"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// BindError answers a request body that ShouldBindJSON refused:
//   - a field that `binding` rules refuse: REQUEST_FIELD_REQUIRED (tag required), REQUEST_FIELD_TOO_LONG {field, max}
//     (a string over its max, counted in characters like a VARCHAR) or REQUEST_FIELD_INVALID, with
//     {field: <JSON name>} (see UseJSONFieldNames);
//   - a value of the wrong JSON type: REQUEST_FIELD_INVALID {field};
//   - anything else (no body, not JSON): REQUEST_BODY_INVALID.
func BindError(c *gin.Context, err error) {
	Error(c, bindError(err))
}

func bindError(err error) *errors.AppError {
	var verrs validator.ValidationErrors
	if stderrors.As(err, &verrs) && len(verrs) > 0 {
		fe := verrs[0]
		field, _, _ := strings.Cut(fe.Field(), "[") // an element of a list (tags[1]) is named by the list
		switch {
		case fe.Tag() == "required":
			return errors.Required(field)
		case fe.Tag() == "max" && fe.Kind() == reflect.String:
			if max, err := strconv.Atoi(fe.Param()); err == nil {
				return errors.TooLong(field, max)
			}
		}
		return errors.FieldInvalid.With("field", field)
	}
	var typeErr *json.UnmarshalTypeError
	if stderrors.As(err, &typeErr) && typeErr.Field != "" {
		field := typeErr.Field
		if i := strings.LastIndex(field, "."); i >= 0 {
			field = field[i+1:]
		}
		return errors.FieldInvalid.With("field", field)
	}
	return errors.BodyInvalid
}

var jsonNamesOnce sync.Once

// UseJSONFieldNames makes gin's validator name a field by its JSON name (`json:"employee_id"` → employee_id), the
// name the client sent, so that BindError's details.field is one the frontend can look up. Call it once at start-up.
func UseJSONFieldNames() {
	jsonNamesOnce.Do(func() {
		v, ok := binding.Validator.Engine().(*validator.Validate)
		if !ok {
			return
		}
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				return ""
			}
			return name
		})
	})
}

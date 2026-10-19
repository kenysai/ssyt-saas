package response

import (
	"encoding/json"
	stderrors "errors"
	"reflect"
	"strings"
	"sync"

	"github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// BindError answers a request body that ShouldBindJSON refused:
//   - a field that `binding` rules refuse: REQUEST_FIELD_REQUIRED (tag required) or REQUEST_FIELD_INVALID, with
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
		if fe.Tag() == "required" {
			return errors.Required(fe.Field())
		}
		return errors.FieldInvalid.With("field", fe.Field())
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

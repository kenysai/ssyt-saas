package response

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/gin-gonic/gin"
)

func TestErrorHelpers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name       string
		call       func(c *gin.Context, msg string)
		wantStatus int
		wantCode   string
	}{
		{"gone", Gone, http.StatusGone, "GONE"},
		{"payload too large", PayloadTooLarge, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			tc.call(c, "boom")

			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantStatus)
			}
			var body Response
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Success || body.Error == nil || body.Error.Code != tc.wantCode || body.Error.Message != "boom" {
				t.Fatalf("unexpected body %s", w.Body.String())
			}
		})
	}
}

func TestFailCarriesStatusCodeAndDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	Fail(c, http.StatusConflict, "RECRUIT_PHONE_TAKEN", "手机号已存在", map[string]any{"id": 7})
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d", w.Code)
	}
	var body Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Success || body.Error == nil || body.Error.Code != "RECRUIT_PHONE_TAKEN" || body.Error.Message != "手机号已存在" {
		t.Fatalf("body: %+v", body)
	}
	if d, ok := body.Error.Details.(map[string]any); !ok || d["id"] != float64(7) {
		t.Fatalf("details: %#v", body.Error.Details)
	}
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) *ErrorInfo {
	t.Helper()
	var body Response
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", w.Body.String(), err)
	}
	if body.Success || body.Error == nil {
		t.Fatalf("not an error answer: %s", w.Body.String())
	}
	return body.Error
}

func TestErrorAnswersAnAppErrorFoundInTheChain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sentinel := apperrors.Def(http.StatusConflict, "TEST_RESPONSE_TAKEN", "“{{name}}”已存在")
	for name, err := range map[string]error{
		"as is":   sentinel.With("name", "我司"),
		"wrapped": fmt.Errorf("save company: %w", sentinel.With("name", "我司")),
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		Error(c, err)
		if w.Code != http.StatusConflict {
			t.Fatalf("%s: status %d", name, w.Code)
		}
		e := decodeError(t, w)
		if e.Code != "TEST_RESPONSE_TAKEN" || e.Message != "“我司”已存在" || e.Details.(map[string]any)["name"] != "我司" {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

func TestErrorNeverSendsTheTextOfAnInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/x", nil)
	secret := `failed to create: ERROR: duplicate key value violates unique constraint "employees_secret_idx" (SQLSTATE 23505)`
	Error(c, fmt.Errorf("wrap: %w", errors.New(secret)))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", w.Code)
	}
	e := decodeError(t, w)
	if e.Code != "INTERNAL_ERROR" || e.Message != "服务器出错了，请稍后重试" || e.Details != nil {
		t.Errorf("body: %+v", e)
	}
	for _, leak := range []string{"duplicate", "employees_secret_idx", "SQLSTATE", "wrap"} {
		if strings.Contains(w.Body.String(), leak) {
			t.Errorf("the answer leaks %q: %s", leak, w.Body.String())
		}
	}
}

func TestLiteralAppErrorKeepsItsCodeDerivedStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	AppError(c, &apperrors.AppError{Code: apperrors.ErrConflict, Message: "x", Details: map[string]string{"reason": "r"}})
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d", w.Code)
	}
}

type bindTarget struct {
	Name       string `json:"name" binding:"required"`
	EmployeeID int    `json:"employee_id" binding:"required"`
	Email      string `json:"email" binding:"omitempty,email"`
	Items      []struct {
		Qty int `json:"qty"`
	} `json:"items"`
}

func TestBindErrorMapsEveryKindOfBadBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	UseJSONFieldNames()
	cases := []struct {
		name, body string
		code       string
		field      string
	}{
		{"missing required field, named as in JSON", `{"employee_id": 1}`, "REQUEST_FIELD_REQUIRED", "name"},
		{"required number left out", `{"name": "a"}`, "REQUEST_FIELD_REQUIRED", "employee_id"},
		{"another rule", `{"name": "a", "employee_id": 1, "email": "nope"}`, "REQUEST_FIELD_INVALID", "email"},
		{"wrong JSON type", `{"name": "a", "employee_id": "seven"}`, "REQUEST_FIELD_INVALID", "employee_id"},
		{"wrong type in a nested row", `{"name": "a", "employee_id": 1, "items": [{"qty": "x"}]}`, "REQUEST_FIELD_INVALID", "qty"},
		{"not JSON", `{nope`, "REQUEST_BODY_INVALID", ""},
		{"no body", ``, "REQUEST_BODY_INVALID", ""},
		{"a JSON array instead of an object", `[1]`, "REQUEST_BODY_INVALID", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			var v bindTarget
			err := c.ShouldBindJSON(&v)
			if err == nil {
				t.Fatal("the body was accepted")
			}
			BindError(c, err)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d", w.Code)
			}
			e := decodeError(t, w)
			if e.Code != tc.code {
				t.Fatalf("code %s, want %s (%s)", e.Code, tc.code, w.Body.String())
			}
			if tc.field != "" {
				if d, _ := e.Details.(map[string]any); d["field"] != tc.field {
					t.Errorf("details %#v, want field %s", e.Details, tc.field)
				}
			} else if e.Details != nil {
				t.Errorf("details %#v, want none", e.Details)
			}
			if strings.Contains(w.Body.String(), "Key: ") || strings.Contains(w.Body.String(), "json:") ||
				strings.Contains(w.Body.String(), "unmarshal") {
				t.Errorf("the validator's or decoder's own text leaked: %s", w.Body.String())
			}
		})
	}
}

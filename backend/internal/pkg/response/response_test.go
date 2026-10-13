package response

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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

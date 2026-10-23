package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// A link's token is a credential: it must not be written to the application log, on success, on failure, or in a panic.
func TestLogsNeverContainATokenFromThePath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer
	log := zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&buf), zap.DebugLevel))
	r := gin.New()
	r.Use(Recovery(log), Logging(log))
	r.GET("/api/offer-link/:token/meta", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/offer-link/:token/verify", func(c *gin.Context) { c.Status(http.StatusForbidden) })
	r.GET("/api/offer-link/:token/boom", func(c *gin.Context) { panic("boom") })
	r.GET("/api/employees/:id", func(c *gin.Context) { c.Status(http.StatusOK) })

	const token = "SECRET-TOKEN-0123456789012345678901234567890123"
	for _, req := range []*http.Request{
		httptest.NewRequest("GET", "/api/offer-link/"+token+"/meta", nil),
		httptest.NewRequest("POST", "/api/offer-link/"+token+"/verify", nil),
		httptest.NewRequest("GET", "/api/offer-link/"+token+"/boom", nil),
		httptest.NewRequest("GET", "/api/employees/42", nil),
	} {
		r.ServeHTTP(httptest.NewRecorder(), req)
	}
	out := buf.String()
	if strings.Contains(out, token) {
		t.Fatalf("the log holds the token:\n%s", out)
	}
	for _, path := range []string{"/api/offer-link/[redacted]/meta", "/api/offer-link/[redacted]/verify", "/api/offer-link/[redacted]/boom", "/api/employees/42"} {
		if strings.Count(out, `"path":"`+path+`"`) == 0 {
			t.Errorf("the log lacks the path %q:\n%s", path, out)
		}
	}
	// a request no route matched is logged as it came
	buf.Reset()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/nothing/here", nil))
	if !strings.Contains(buf.String(), `"path":"/api/nothing/here"`) {
		t.Errorf("an unmatched path: %s", buf.String())
	}
}

// A request no route matched (an extra segment after the token, the wrong method) still carries the token in its
// path: for the routes whose address is a credential the log gets the prefix and "[redacted]", never the token.
func TestUnmatchedPathsOfTokenRoutesAreRedacted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const token = "SECRET-TOKEN-0123456789012345678901234567890123"
	for _, methodNotAllowed := range []bool{false, true} {
		var buf bytes.Buffer
		log := zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&buf), zap.DebugLevel))
		r := gin.New()
		r.HandleMethodNotAllowed = methodNotAllowed
		r.Use(Logging(log))
		r.POST("/api/offer-link/:token/verify", func(c *gin.Context) { c.Status(http.StatusOK) })
		r.GET("/api/interview-feedback/:token", func(c *gin.Context) { c.Status(http.StatusOK) })
		r.PUT("/api/exam-link/:token/answers", func(c *gin.Context) { c.Status(http.StatusOK) })

		for _, tc := range []struct{ method, path, want string }{
			{"GET", "/api/offer-link/" + token + "/verify", "/api/offer-link/[redacted]"},                // wrong method
			{"POST", "/api/offer-link/" + token + "/verify/extra", "/api/offer-link/[redacted]"},         // extra segment
			{"POST", "/api/offer-link//" + token + "/verify", "/api/offer-link/[redacted]"},              // empty segment first
			{"PUT", "/api/interview-feedback/" + token, "/api/interview-feedback/[redacted]"},            // wrong method
			{"GET", "/api/interview-feedback/" + token + "/extra", "/api/interview-feedback/[redacted]"}, // extra segment
			{"POST", "/api/exam-link/" + token + "/answers", "/api/exam-link/[redacted]"},                // wrong method
			{"GET", "/api/exam-link/" + token, "/api/exam-link/[redacted]"},                              // no such route
			{"PUT", "/api/exam-link/" + token + "/answers/extra", "/api/exam-link/[redacted]"},           // extra segment
		} {
			buf.Reset()
			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.path, nil))
			out := buf.String()
			if strings.Contains(out, token) {
				t.Errorf("%s %s (405 on=%v): the log holds the token:\n%s", tc.method, tc.path, methodNotAllowed, out)
			}
			if !strings.Contains(out, `"path":"`+tc.want+`"`) {
				t.Errorf("%s %s (405 on=%v): want path %q in\n%s", tc.method, tc.path, methodNotAllowed, tc.want, out)
			}
		}
	}
}

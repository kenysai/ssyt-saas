package recruitment

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestValidateUploadFile(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		size     int64
		allowed  []string
		wantErr  error
	}{
		{"pdf resume ok", "cv.PDF", 1024, resumeExtensions, nil},
		{"docx resume ok", "cv.docx", 1024, resumeExtensions, nil},
		{"doc not extractable", "cv.doc", 1024, resumeExtensions, ErrUnsupportedFileType},
		{"doc attachment ok", "cv.doc", 1024, attachmentExtensions, nil},
		{"exe rejected", "evil.exe", 10, attachmentExtensions, ErrUnsupportedFileType},
		{"no extension rejected", "resume", 10, attachmentExtensions, ErrUnsupportedFileType},
		{"at limit ok", "cv.pdf", maxUploadFileBytes, resumeExtensions, nil},
		{"over limit", "cv.pdf", maxUploadFileBytes + 1, resumeExtensions, ErrUploadTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateUploadFile(tc.filename, tc.size, tc.allowed)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func multipartRequest(t *testing.T, payload []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("source", "test"); err != nil {
		t.Fatal(err)
	}
	fw, err := w.CreateFormFile("file", "cv.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestParseUploadForm(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("within limit", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = multipartRequest(t, bytes.Repeat([]byte("a"), 1024))
		if err := parseUploadForm(c, 64<<10); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.PostForm("source") != "test" {
			t.Fatal("form fields should be readable after parsing")
		}
	})

	t.Run("over limit", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = multipartRequest(t, bytes.Repeat([]byte("a"), 128<<10))
		err := parseUploadForm(c, 64<<10)
		if !errors.Is(err, ErrUploadTooLarge) {
			t.Fatalf("err = %v, want ErrUploadTooLarge", err)
		}
	})

	t.Run("not multipart", func(t *testing.T) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/upload", bytes.NewBufferString("{}"))
		c.Request.Header.Set("Content-Type", "application/json")
		err := parseUploadForm(c, 64<<10)
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("err = %v, want ErrInvalidInput", err)
		}
	})
}

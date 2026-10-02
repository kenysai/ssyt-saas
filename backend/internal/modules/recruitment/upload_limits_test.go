package recruitment

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCheckUploadSize(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		size     int64
		wantErr  error
	}{
		{"pdf ok", "cv.PDF", 1024, nil},
		{"doc ok", "cv.doc", 1024, nil},
		{"any extension ok", "photo.png", 1024, nil},
		{"no extension ok", "resume", 10, nil},
		{"at limit ok", "cv.pdf", maxUploadFileBytes, nil},
		{"over limit", "cv.pdf", maxUploadFileBytes + 1, ErrUploadTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkUploadSize(tc.filename, tc.size)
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

// A file the handler rejected (e.g. oversized) must be recorded as that
// file's own failure rather than aborting the batch.
func TestProcessBatchFileRejectedFileFails(t *testing.T) {
	var mu sync.Mutex
	file := BatchFile{Filename: "huge.pdf", Err: checkUploadSize("huge.pdf", maxUploadFileBytes+1)}
	out := (&Service{}).processBatchFile(context.Background(), 0, 3, file, &Job{ID: 1}, 0, &mu)
	if !out.fail || out.success || out.dup {
		t.Fatalf("outcome = %+v, want fail only", out)
	}
	if !strings.Contains(out.log, "huge.pdf") {
		t.Fatalf("log %q should name the file", out.log)
	}
}

// Formats the extractor can't parse fail per file, as before the whitelist.
func TestProcessBatchFileUnsupportedFormatFails(t *testing.T) {
	var mu sync.Mutex
	file := BatchFile{Filename: "cv.doc", Content: []byte("legacy word file")}
	out := (&Service{}).processBatchFile(context.Background(), 0, 1, file, &Job{ID: 1}, 0, &mu)
	if !out.fail || out.success || out.dup {
		t.Fatalf("outcome = %+v, want fail only", out)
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

//go:build integration

// Package apitest holds API integration tests that exercise the real gin engine
// and real SQL against the test database (see internal/testutil/README.md).
// Run with: make test-api
package apitest

import (
	"bytes"
	"mime/multipart"
	"strconv"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

type page struct {
	Items    []map[string]any `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

func listPage(t *testing.T, r *testutil.Resp) page {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("list: %s", r)
	}
	var p page
	r.Decode(t, &p)
	return p
}

func names(p page) []string {
	out := []string{}
	for _, it := range p.Items {
		out = append(out, it["name"].(string))
	}
	return out
}

func idOf(m map[string]any) int { return int(m["id"].(float64)) }

func want(t *testing.T, r *testutil.Resp, status int) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("want HTTP %d, got %s", status, r)
	}
}

func multipartFile(t *testing.T, field, filename string, content []byte, fields map[string]string) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(content)
	w.Close()
	return w.FormDataContentType(), buf.Bytes()
}

func itoa(n int) string { return strconv.Itoa(n) }

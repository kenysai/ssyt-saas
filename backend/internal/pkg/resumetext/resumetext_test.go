package resumetext

import (
	"os"
	"strings"
	"testing"
)

func TestExtractPDF(t *testing.T) {
	data, err := os.ReadFile("testdata/sample.pdf")
	if err != nil {
		t.Fatalf("failed to read test fixture: %v", err)
	}

	text, err := Extract(".pdf", data)
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if !strings.Contains(text, "Hello Resume") {
		t.Errorf("Extract() = %q, want it to contain %q", text, "Hello Resume")
	}
}

func TestExtractTxt(t *testing.T) {
	text, err := Extract(".TXT", []byte("plain text resume"))
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if text != "plain text resume" {
		t.Errorf("Extract() = %q, want %q", text, "plain text resume")
	}
}

func TestExtractUnsupported(t *testing.T) {
	_, err := Extract(".xyz", []byte("data"))
	if err == nil {
		t.Fatal("Extract() expected error for unsupported format, got nil")
	}
}

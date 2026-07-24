package storage

import (
	"strings"
	"testing"
)

func TestSaveOpenDelete(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	key, size, err := s.Save("candidates/42", ".pdf", strings.NewReader("resume content"))
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if size != int64(len("resume content")) {
		t.Errorf("Save() size = %d, want %d", size, len("resume content"))
	}
	if !strings.HasPrefix(key, "candidates/42/") {
		t.Errorf("Save() key = %q, want prefix %q", key, "candidates/42/")
	}

	f, err := s.Open(key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	buf := make([]byte, 64)
	n, _ := f.Read(buf)
	f.Close()
	if got := string(buf[:n]); got != "resume content" {
		t.Errorf("Open() content = %q, want %q", got, "resume content")
	}

	if err := s.Delete(key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := s.Open(key); err == nil {
		t.Error("Open() after Delete() expected error, got nil")
	}
}

func TestResolveRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := s.Open("../../etc/passwd"); err == nil {
		t.Error("Open() with path traversal key expected error, got nil")
	}
}

func TestDeleteNonExistentIsNotError(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := s.Delete("candidates/1/nope.pdf"); err != nil {
		t.Errorf("Delete() of missing file error = %v, want nil", err)
	}
}

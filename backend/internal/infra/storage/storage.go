// Package storage provides local-disk file storage for uploaded attachments
// (candidate resumes, portfolios, etc). Files are addressed by an opaque key
// returned from Save and are never interpreted or served directly from the
// caller-provided filename, to avoid path traversal.
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Storage struct {
	baseDir string
}

func New(baseDir string) (*Storage, error) {
	absDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve storage base dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create storage base dir: %w", err)
	}
	return &Storage{baseDir: absDir}, nil
}

// Save writes the content of r under a namespaced, randomly generated key and
// returns that key (not a filesystem path) along with the number of bytes
// written. namespace groups files on disk (e.g. "candidates/42") but is not
// otherwise validated against the caller-provided ext.
func (s *Storage) Save(namespace string, ext string, r io.Reader) (key string, size int64, err error) {
	name, err := randomFilename(ext)
	if err != nil {
		return "", 0, err
	}

	dir := filepath.Join(s.baseDir, filepath.Clean(namespace))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, fmt.Errorf("failed to create storage dir: %w", err)
	}

	key = filepath.ToSlash(filepath.Join(namespace, name))
	fullPath := filepath.Join(s.baseDir, filepath.Clean(key))

	f, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, fmt.Errorf("failed to create file: %w", err)
	}
	defer f.Close()

	n, err := io.Copy(f, r)
	if err != nil {
		return "", 0, fmt.Errorf("failed to write file: %w", err)
	}

	return key, n, nil
}

// Open returns a reader for the file previously stored under key.
// The caller must Close the returned file.
func (s *Storage) Open(key string) (*os.File, error) {
	fullPath, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	return os.Open(fullPath)
}

// Delete removes the file previously stored under key. Deleting a
// non-existent key is not an error.
func (s *Storage) Delete(key string) error {
	fullPath, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete file: %w", err)
	}
	return nil
}

// resolve turns a storage key into an absolute filesystem path, rejecting any
// key that would escape baseDir.
func (s *Storage) resolve(key string) (string, error) {
	cleanKey := filepath.Clean("/" + key) // force key to be treated as rooted before joining
	fullPath := filepath.Join(s.baseDir, cleanKey)

	if fullPath != s.baseDir && !strings.HasPrefix(fullPath, s.baseDir+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid storage key")
	}

	return fullPath, nil
}

func randomFilename(ext string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("failed to generate filename: %w", err)
	}
	name := hex.EncodeToString(b)
	if ext != "" {
		name += ext
	}
	return name, nil
}

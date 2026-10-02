package recruitment

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// maxUploadFileBytes caps any single uploaded resume/attachment.
	maxUploadFileBytes int64 = 20 << 20 // 20 MB
	// maxBatchUploadBytes caps the whole batch-upload request body.
	maxBatchUploadBytes int64 = 100 << 20 // 100 MB
	// multipartOverhead leaves room for form fields and part headers on top
	// of the file payload itself.
	multipartOverhead int64 = 1 << 20
	// multipartMemory is how much of the form is buffered in memory before
	// spilling file parts to temp files (same as gin's default).
	multipartMemory int64 = 32 << 20
)

// resumeExtensions are the formats internal/pkg/resumetext.Extract can parse;
// endpoints that must extract text from the upload accept only these.
var resumeExtensions = []string{".pdf", ".docx", ".txt"}

// attachmentExtensions are accepted for stored candidate attachments. .doc is
// allowed for storage/download even though it can't be text-extracted.
var attachmentExtensions = []string{".pdf", ".doc", ".docx", ".txt"}

// parseUploadForm caps the request body at limit and parses the multipart
// form up front, so an oversized body surfaces as ErrUploadTooLarge instead
// of being silently swallowed by a later c.PostForm call.
func parseUploadForm(c *gin.Context, limit int64) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.Request.ParseMultipartForm(multipartMemory); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return fmt.Errorf("%w (limit %d MB)", ErrUploadTooLarge, limit>>20)
		}
		return invalidInput("multipart form is required")
	}
	return nil
}

// validateUploadFile enforces the per-file size cap and extension whitelist.
func validateUploadFile(filename string, size int64, allowed []string) error {
	if size > maxUploadFileBytes {
		return fmt.Errorf("%w: %s exceeds %d MB", ErrUploadTooLarge, filename, maxUploadFileBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(filename))
	for _, a := range allowed {
		if ext == a {
			return nil
		}
	}
	return fmt.Errorf("%w %q for %s, allowed: %s", ErrUnsupportedFileType, ext, filename, strings.Join(allowed, ", "))
}

package recruitment

import (
	"errors"
	"fmt"
	"net/http"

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

// checkUploadSize enforces the per-file size cap. File type is not checked
// here: resume endpoints fail later in text extraction for formats they can't
// parse, and attachments are stored and served as opaque downloads.
func checkUploadSize(filename string, size int64) error {
	if size > maxUploadFileBytes {
		return fmt.Errorf("%w: %s exceeds %d MB", ErrUploadTooLarge, filename, maxUploadFileBytes>>20)
	}
	return nil
}

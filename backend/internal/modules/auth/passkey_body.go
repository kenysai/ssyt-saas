package auth

import (
	"bytes"
	"encoding/json"
	"io"
)

// newRawBody wraps a json.RawMessage as an io.ReadCloser for http.Request.Body.
func newRawBody(data json.RawMessage) io.ReadCloser {
	return io.NopCloser(bytes.NewReader(data))
}

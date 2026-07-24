// Package resumetext extracts plain text from uploaded resume files (PDF,
// DOCX, plain text) so it can be fed to AI scoring.
package resumetext

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/ledongthuc/pdf"
	"github.com/nguyenthenguyen/docx"
)

// ErrUnsupportedFormat is returned when the file extension has no registered extractor.
var ErrUnsupportedFormat = errors.New("unsupported resume file format")

// Extract reads plain text out of a resume file. ext should include the
// leading dot (e.g. ".pdf") and is matched case-insensitively. data is the
// full file content and must support random access for the PDF/DOCX zip
// readers.
func Extract(ext string, data []byte) (string, error) {
	switch strings.ToLower(ext) {
	case ".pdf":
		return extractPDF(data)
	case ".docx":
		return extractDocx(data)
	case ".txt":
		return string(data), nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, ext)
	}
}

func extractPDF(data []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("failed to open pdf: %w", err)
	}

	textReader, err := r.GetPlainText()
	if err != nil {
		return "", fmt.Errorf("failed to extract pdf text: %w", err)
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, textReader); err != nil {
		return "", fmt.Errorf("failed to read pdf text: %w", err)
	}

	return buf.String(), nil
}

var (
	docxTagRe   = regexp.MustCompile(`<[^>]+>`)
	docxSpaceRe = regexp.MustCompile(`[ \t]+`)
)

func extractDocx(data []byte) (string, error) {
	r, err := docx.ReadDocxFromMemory(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("failed to open docx: %w", err)
	}
	defer r.Close()

	rawXML := r.Editable().GetContent()

	// GetContent returns the raw document XML. Paragraph/break tags carry
	// the line structure we want to preserve before tags are stripped.
	text := strings.NewReplacer(
		"</w:p>", "\n",
		"<w:br/>", "\n",
		"<w:tab/>", "\t",
	).Replace(rawXML)
	text = docxTagRe.ReplaceAllString(text, "")
	text = docxSpaceRe.ReplaceAllString(text, " ")

	return text, nil
}

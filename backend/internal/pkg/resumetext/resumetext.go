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
	var text string
	var err error
	switch strings.ToLower(ext) {
	case ".pdf":
		text, err = extractPDF(data)
	case ".docx":
		text, err = extractDocx(data)
	case ".txt":
		text = string(data)
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, ext)
	}
	if err != nil {
		return "", err
	}
	return normalize(text), nil
}

var blankLinesRe = regexp.MustCompile(`\n{3,}`)

// normalize strips per-line trailing whitespace and collapses runs of 3+
// blank lines (common PDF page-break/layout artifacts) down to one, so the
// AI prompt doesn't spend tokens on formatting noise that carries no signal.
func normalize(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	text = strings.Join(lines, "\n")
	text = blankLinesRe.ReplaceAllString(text, "\n\n")
	return strings.Trim(text, "\n")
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

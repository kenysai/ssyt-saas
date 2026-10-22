package resumetext

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	_ "image/jpeg" // registered for image.DecodeConfig only; nothing is ever decoded
	_ "image/png"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Kind is what a file really is, decided from its content.
type Kind string

const (
	KindPDF  Kind = "pdf"
	KindDOCX Kind = "docx"
	KindDOC  Kind = "doc"
	KindTXT  Kind = "txt"
	KindPNG  Kind = "png"
	KindJPEG Kind = "jpeg"
	KindWEBP Kind = "webp"
)

// IsImage is true for the picture kinds (resumes that only a vision model can read).
func (k Kind) IsImage() bool { return k == KindPNG || k == KindJPEG || k == KindWEBP }

// MIME is the media type of an image kind ("" for the others).
func (k Kind) MIME() string {
	switch k {
	case KindPNG:
		return "image/png"
	case KindJPEG:
		return "image/jpeg"
	case KindWEBP:
		return "image/webp"
	}
	return ""
}

// ErrUnknownType: the content is none of the supported kinds (an executable renamed to .pdf lands here).
var ErrUnknownType = errors.New("unrecognised file type")

// ErrBadExtension: the file name's extension is not one of the supported ones.
var ErrBadExtension = errors.New("unsupported file extension")

// ErrImageTooLarge: a picture beyond MaxImageBytes or MaxImageSide.
var ErrImageTooLarge = errors.New("image too large")

var allowedExt = map[string]bool{
	".pdf": true, ".docx": true, ".doc": true, ".txt": true,
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true,
}

// DocumentExtensions are the extensions of the text-bearing resume formats, ImageExtensions of the pictures.
var (
	DocumentExtensions = []string{".pdf", ".docx", ".doc", ".txt"}
	ImageExtensions    = []string{".png", ".jpg", ".jpeg", ".webp"}
)

// ExtensionAllowed reports whether name ends in a supported extension (any case).
func ExtensionAllowed(name string) bool {
	return allowedExt[strings.ToLower(filepath.Ext(name))]
}

// Detect decides the kind of an uploaded file. The content decides, never the name: a name is only required to
// carry a supported extension. A mismatch between the two is accepted on purpose (a DOCX saved as ".doc" is
// common); what the content is not allowed to be is anything unsupported, which is how an executable renamed
// "resume.pdf" is refused. size is the number of bytes ra holds.
func Detect(name string, ra io.ReaderAt, size int64) (Kind, error) {
	if !ExtensionAllowed(name) {
		return "", ErrBadExtension
	}
	return Sniff(ra, size)
}

// DetectBytes is Detect for a file held in memory.
func DetectBytes(name string, data []byte) (Kind, error) {
	return Detect(name, bytes.NewReader(data), int64(len(data)))
}

// Sniff decides the kind from the content: PDF by its header, DOCX as a ZIP with word/document.xml, DOC as an
// OLE2 file holding a WordDocument stream, pictures by their magic numbers (and a sane size), and text as
// UTF-8, UTF-16 with a byte order mark, or GB18030 without binary bytes.
func Sniff(ra io.ReaderAt, size int64) (Kind, error) {
	if size <= 0 {
		return "", ErrUnknownType
	}
	head := make([]byte, 4096)
	n, _ := ra.ReadAt(head, 0)
	head = head[:n]

	switch {
	case bytes.Contains(head[:min(len(head), 1024)], []byte("%PDF-")):
		return KindPDF, nil
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return sniffZip(ra, size)
	case bytes.HasPrefix(head, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		if holdsWordDocument(ra, size) {
			return KindDOC, nil
		}
		return "", ErrUnknownType
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return checkImage(KindPNG, ra, size)
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return checkImage(KindJPEG, ra, size)
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return checkImage(KindWEBP, ra, size)
	}
	if looksLikeText(head, size > int64(len(head))) {
		return KindTXT, nil
	}
	return "", ErrUnknownType
}

func sniffZip(ra io.ReaderAt, size int64) (Kind, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil || len(zr.File) > MaxZipEntries {
		return "", ErrUnknownType
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			return KindDOCX, nil
		}
	}
	return "", ErrUnknownType // an .xlsx, a .jar, an .odt ...
}

// holdsWordDocument looks for the UTF-16 directory entry name "WordDocument" that every Word 97+ file has; an
// Excel or PowerPoint file (also OLE2) has none. It reads in chunks and stops at the first hit.
func holdsWordDocument(ra io.ReaderAt, size int64) bool {
	const chunk = 1 << 20
	needle := []byte("W\x00o\x00r\x00d\x00D\x00o\x00c\x00u\x00m\x00e\x00n\x00t\x00")
	buf := make([]byte, chunk+len(needle))
	for off := int64(0); off < size; off += chunk {
		n, _ := ra.ReadAt(buf, off)
		if bytes.Contains(buf[:n], needle) {
			return true
		}
		if n < len(buf) {
			break
		}
	}
	return false
}

func checkImage(k Kind, ra io.ReaderAt, size int64) (Kind, error) {
	if size > MaxImageBytes {
		return "", ErrImageTooLarge
	}
	if k == KindWEBP {
		return k, nil // no decoder is registered; the size cap is all that is checked
	}
	cfg, _, err := image.DecodeConfig(io.NewSectionReader(ra, 0, size))
	if err != nil {
		return "", ErrUnknownType
	}
	if cfg.Width > MaxImageSide || cfg.Height > MaxImageSide || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", ErrImageTooLarge
	}
	return k, nil
}

// looksLikeText: no NUL and no other control bytes, and valid UTF-8, UTF-16 behind a byte order mark, or
// GB18030. more says the head is only a prefix of the file (so it may end in the middle of a character).
func looksLikeText(head []byte, more bool) bool {
	if len(head) == 0 {
		return false
	}
	if bytes.HasPrefix(head, []byte{0xFF, 0xFE}) || bytes.HasPrefix(head, []byte{0xFE, 0xFF}) {
		return true // UTF-16 text has NULs, so it is recognised by its mark alone
	}
	for _, b := range head {
		if b == 0 || (b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f') || b == 0x7f {
			return false
		}
	}
	h := head
	if more { // drop a character cut by the end of the window
		for i := 0; i < 3 && len(h) > 0 && !utf8.Valid(h); i++ {
			h = h[:len(h)-1]
		}
	}
	if utf8.Valid(bytes.TrimPrefix(h, []byte{0xEF, 0xBB, 0xBF})) {
		return true
	}
	dec, err := simplifiedchinese.GB18030.NewDecoder().Bytes(h)
	if err != nil {
		return false
	}
	return !bytes.ContainsRune(dec, utf8.RuneError)
}

package resumetext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	nsWord = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	nsMC   = "http://schemas.openxmlformats.org/markup-compatibility/2006"
)

// extractDocx reads the text of a DOCX straight from its XML: the paragraphs, line breaks, tabs and table
// cells of the body (text boxes included) and of the headers (a resume often keeps the name and phone there).
// It reads only those parts, each through a size limit, so a zip bomb cannot unpack in memory; nothing else in
// the archive is opened.
func extractDocx(data []byte) (string, error) { return extractDocxLimit(data, MaxDocxUncompressed) }

// extractDocxLimit is extractDocx with the unpacked-size cap as a parameter (tests use a small one).
func extractDocxLimit(data []byte, limit uint64) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("%w: not a zip", ErrUnreadable)
	}
	if len(zr.File) > MaxZipEntries {
		return "", fmt.Errorf("%w: too many entries", ErrUnreadable)
	}
	var total uint64
	var body *zip.File
	var headers []*zip.File
	for _, f := range zr.File {
		total += f.UncompressedSize64
		switch {
		case f.Name == "word/document.xml":
			body = f
		case strings.HasPrefix(f.Name, "word/header") && strings.HasSuffix(f.Name, ".xml"):
			headers = append(headers, f)
		}
	}
	if total > limit {
		return "", fmt.Errorf("%w: unpacks to too much", ErrUnreadable)
	}
	if body == nil {
		return "", fmt.Errorf("%w: no document.xml", ErrUnreadable)
	}
	sort.Slice(headers, func(i, j int) bool { return headers[i].Name < headers[j].Name })

	var out strings.Builder
	for _, f := range append(headers, body) {
		text, err := wordText(f, limit)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrUnreadable, err)
		}
		out.WriteString(text)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// wordText streams one WordprocessingML part and returns its text.
func wordText(f *zip.File, limit uint64) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	// the declared size can lie: the limit is on what is really read
	dec := xml.NewDecoder(io.LimitReader(rc, int64(limit)))
	var (
		out        bytes.Buffer
		inText     bool
		fallbackAt = -1 // depth of an open mc:Fallback (the duplicate of a text box), -1 = none
		depth      int
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Space == nsMC && t.Name.Local == "Fallback" && fallbackAt < 0 {
				fallbackAt = depth
			}
			if fallbackAt >= 0 || t.Name.Space != nsWord {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				out.WriteByte('\t')
			case "br", "cr":
				out.WriteByte('\n')
			}
		case xml.EndElement:
			if fallbackAt == depth {
				fallbackAt = -1
			}
			depth--
			if fallbackAt >= 0 || t.Name.Space != nsWord {
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				out.WriteByte('\n')
			case "tc": // a table cell: its last paragraph break becomes the tab between cells
				out.Truncate(len(bytes.TrimRight(out.Bytes(), "\n")))
				out.WriteByte('\t')
			case "tr":
				out.Truncate(len(bytes.TrimRight(out.Bytes(), "\t")))
				out.WriteByte('\n')
			}
		case xml.CharData:
			if inText && fallbackAt < 0 {
				out.Write(t)
			}
		}
	}
	return out.String(), nil
}

package resumetext

import (
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxFilenameRunes is the longest stored file name (the resume_file_name column is VARCHAR(255)).
const MaxFilenameRunes = 255

// SanitizeFilename makes an uploaded file's name safe to store and to put in a Content-Disposition header: only
// the last path element (either kind of separator), no control, format, bidirectional-override or zero-width
// characters (the tricks of a name like "resume‮fdp.exe"), no leading dots or surrounding spaces, at most
// MaxFilenameRunes characters with the extension kept. It never returns "": an empty result is "resume".
// The name is only ever used as a label; the stored file has a random key.
func SanitizeFilename(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = strings.ReplaceAll(name, `\`, "/")
	name = path.Base(name) // "" and "/" become "." and "/"
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r):
			continue // includes U+202A-202E, U+2066-2069, U+200B-200F, U+FEFF
		case r == '"' || r == '<' || r == '>' || r == '|' || r == '*' || r == '?' || r == ':':
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), " .")
	if out == "" || out == "/" {
		return "resume"
	}
	if utf8.RuneCountInString(out) > MaxFilenameRunes {
		ext := path.Ext(out)
		if utf8.RuneCountInString(ext) > 16 {
			ext = ""
		}
		stem := []rune(strings.TrimSuffix(out, ext))
		out = string(stem[:MaxFilenameRunes-utf8.RuneCountInString(ext)]) + ext
	}
	return out
}

// ContentDisposition is the Content-Disposition header of a download: "attachment" with an ASCII fallback name
// (filename=) and the real name percent-encoded (filename*=UTF-8”), so every browser shows the right name and
// no character of the name can break out of the header.
func ContentDisposition(name string) string {
	name = SanitizeFilename(name)
	var ascii strings.Builder
	for _, r := range name {
		switch {
		case r == '"' || r == '\\' || r == '%' || r == ';':
			ascii.WriteByte('_')
		case r >= 0x20 && r < 0x7f:
			ascii.WriteRune(r)
		default:
			ascii.WriteByte('_')
		}
	}
	var enc strings.Builder
	for _, c := range []byte(name) {
		if isAttrChar(c) {
			enc.WriteByte(c)
		} else {
			fmt.Fprintf(&enc, "%%%02X", c)
		}
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii.String(), enc.String())
}

// isAttrChar is RFC 5987's attr-char.
func isAttrChar(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}

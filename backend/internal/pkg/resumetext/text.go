package resumetext

import (
	"bytes"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// decodeText turns the bytes of a plain-text resume into a string: UTF-8 (a byte order mark dropped), UTF-16
// behind its byte order mark, otherwise GB18030, the encoding of the Chinese Windows notepad's "ANSI" files.
// Bytes that fit none are dropped rather than rendered as noise.
func decodeText(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		if out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data); err == nil {
			return string(out)
		}
	case utf8.Valid(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})):
		return string(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
		return string(out)
	}
	return string(bytes.ToValidUTF8(data, nil))
}

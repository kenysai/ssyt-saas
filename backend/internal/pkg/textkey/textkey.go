// Package textkey decides when two short texts (a city, a workplace name) are the same: ignoring case and
// whitespace, where whitespace is exactly unicode.IsSpace. The SQL functions text_key and text_clean (migration
// 000052) implement the same rules for the database; use SQL() in queries so both sides never drift apart.
package textkey

import (
	"strings"
	"unicode"
)

// Clean is the stored form of a text: trimmed, every run of whitespace replaced by one ASCII space.
func Clean(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

// Key is the comparison form: all whitespace removed, case folded.
func Key(s string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(s, unicode.IsSpace), ""))
}

// SQL returns the SQL expression for Key(expr).
func SQL(expr string) string {
	return "text_key(" + expr + ")"
}

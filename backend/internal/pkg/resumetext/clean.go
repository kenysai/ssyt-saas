package resumetext

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

var (
	cjkWordRe   = regexp.MustCompile(`[\x{4e00}-\x{9fa5}]{2,}`)
	latinWordRe = regexp.MustCompile(`[a-zA-Z]{3,}`)
)

func isCJK(r rune) bool { return r >= 0x4e00 && r <= 0x9fa5 }

// IsGarbage decides whether extracted text is noise rather than a resume, which is what a PDF without a text
// layer or with unmapped fonts gives. It is rims' rule: fewer than 20 characters, or fewer than 10 "meaningful
// words" (2+ Chinese characters in a row, or 3+ Latin letters), or Chinese below 5% of a text under 1000
// characters. One more rule is ours: more than 10% of the characters being replacement, private-use or Latin-1
// symbol characters, which is how a font with unmapped glyphs shows up, and which the rules above miss in a
// long text.
func IsGarbage(text string) bool {
	trimmed := strings.TrimSpace(text)
	n := utf8.RuneCountInString(trimmed)
	if n < 20 {
		return true
	}
	if len(cjkWordRe.FindAllString(trimmed, -1))+len(latinWordRe.FindAllString(trimmed, -1)) < 10 {
		return true
	}
	cjk, odd := 0, 0
	for _, r := range trimmed {
		switch {
		case isCJK(r):
			cjk++
		case r == unicode.ReplacementChar, r >= 0xe000 && r <= 0xf8ff, r >= 0x80 && r <= 0xff && r != '·' && r != '×' && r != '°' && r != '±' && r != '€':
			odd++
		}
	}
	if float64(cjk)/float64(n) < 0.05 && n < 1000 {
		return true
	}
	return float64(odd)/float64(n) > 0.10
}

// MinimalClean is rims' pre-processing for the AI cleaning step: runs of blank lines are merged into one and
// lines holding one single non-Chinese character (watermark debris) are dropped. Watermarks and other noise
// are left for the model.
func MinimalClean(text string) string {
	if text == "" {
		return text
	}
	out := make([]string, 0, 64)
	lastBlank := false
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		ln := strings.TrimRightFunc(raw, unicode.IsSpace)
		stripped := strings.TrimSpace(ln)
		if stripped == "" {
			if !lastBlank {
				out = append(out, "")
				lastBlank = true
			}
			continue
		}
		lastBlank = false
		if utf8.RuneCountInString(stripped) == 1 {
			r, _ := utf8.DecodeRuneInString(stripped)
			if !isCJK(r) {
				continue
			}
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

// NormalizeText prepares extracted text: control characters (but not newline and tab) and invisible format
// characters are dropped, no-break spaces become plain spaces, and the Kangxi radicals and CJK compatibility ideographs that PDF fonts often map their glyphs to ("⼈" for
// "人", "⽤" for "用") become the ordinary characters, since otherwise every search and every phone/name
// comparison sees different letters. Fullwidth punctuation is left alone.
func NormalizeText(text string) string {
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "\ufffd"), "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
			b.WriteRune('\n')
		case r == ' ':
			b.WriteRune(' ')
		case r == '\u00a0':
			b.WriteRune(' ')
		case unicode.IsControl(r), r == '\u200b', r == '\u200c', r == '\u200d', r == '\u2060', r == '\ufeff', r == '\u00ad':
			// dropped
		case r >= 0x2e80 && r <= 0x2fdf, r >= 0xf900 && r <= 0xfaff:
			b.WriteString(norm.NFKC.String(string(r)))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Tidy is what every extractor ends with: NormalizeText, MinimalClean, surrounding blank lines trimmed, and
// the text capped at MaxTextRunes.
func Tidy(text string) string {
	text = strings.Trim(MinimalClean(NormalizeText(text)), "\n \t")
	if utf8.RuneCountInString(text) > MaxTextRunes {
		text = string([]rune(text)[:MaxTextRunes])
	}
	return text
}

// RuneLen is the length of text in characters, the unit of MinTextRunes.
func RuneLen(text string) int { return utf8.RuneCountInString(strings.TrimSpace(text)) }

// quality of an extraction result, best first.
type quality int

const (
	qUsable  quality = iota // long enough and not noise
	qShort                  // some real text, under MinTextRunes
	qGarbage                // noise, or nothing
)

func classify(text string) quality {
	n := RuneLen(text)
	switch {
	case n == 0:
		return qGarbage
	case n < MinTextRunes:
		return qShort
	case IsGarbage(text):
		return qGarbage
	}
	return qUsable
}

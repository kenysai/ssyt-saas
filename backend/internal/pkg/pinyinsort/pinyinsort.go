// Package pinyinsort computes the key a list of Chinese names (workplaces) is sorted by: the names in pinyin order,
// common polyphonic place names read the way the place is called (厦门 xia men, not sha men), Latin letters and digits
// sorting by themselves so that "Alpha" stands among the A names.
package pinyinsort

import (
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

// correction is how a name starting with prefix is read. The dictionary's first reading of these characters is not
// the one of the place (厦 sha, 长 zhang, 重 zhong, 都 dou, 佛 fu, ...).
type correction struct{ prefix, pinyin string }

// corrections: the place names whose dictionary reading is wrong, matched on the leading characters of a name. They
// cover the main cities of the base_cities seed (migration 000049) and the common polyphonic place names.
var corrections = []correction{
	{"厦门", "xia men"},
	{"长沙", "chang sha"},
	{"长春", "chang chun"},
	{"长治", "chang zhi"},
	{"重庆", "chong qing"},
	{"成都", "cheng du"},
	{"佛山", "fo shan"},
	{"蚌埠", "beng bu"},
	{"六安", "lu an"},
	{"丽水", "li shui"},
	{"乐山", "le shan"},
	{"乐清", "yue qing"},
	{"东莞", "dong guan"},
	{"番禺", "pan yu"},
	{"大理", "da li"},
	{"单县", "shan xian"},
	{"莘县", "shen xian"},
	{"曲阜", "qu fu"},
	{"尉氏", "yu shi"},
	{"铅山", "yan shan"},
	{"台州", "tai zhou"},
	{"吕梁", "lv liang"},
}

var args = pinyin.NewArgs() // style Normal: lower-case ASCII without tones, ü written v; first reading only

// Key is the sort key of a name: one token per Chinese character (its pinyin) and per run of Latin letters or digits
// (lower-cased, full-width forms folded to ASCII), separated by single spaces, so that a shorter syllable sorts before
// a longer one starting the same way (西安 xi an before 厦门 xia men). Other characters (spaces, punctuation) are left
// out; a Chinese character the dictionary does not know stands for itself.
func Key(name string) string {
	var tokens []string
	rest := []rune(strings.TrimSpace(name))
	for _, c := range corrections {
		if p := []rune(c.prefix); len(rest) >= len(p) && string(rest[:len(p)]) == c.prefix {
			tokens = append(tokens, strings.Fields(c.pinyin)...)
			rest = rest[len(p):]
			break
		}
	}
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			tokens = append(tokens, word.String())
			word.Reset()
		}
	}
	for _, r := range rest {
		if r >= 0xFF01 && r <= 0xFF5E { // full-width ASCII
			r -= 0xFEE0
		}
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			if py := pinyin.SinglePinyin(r, args); len(py) > 0 && py[0] != "" {
				tokens = append(tokens, py[0])
			} else {
				tokens = append(tokens, string(r))
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word.WriteRune(unicode.ToLower(r))
		default:
			flush()
		}
	}
	flush()
	return strings.Join(tokens, " ")
}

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
	// 长 starts a place name as chang (长宁, 长安, 长乐, 长兴, 长江路, ...); the dictionary reads it zhang
	{"长", "chang"},
	{"都江堰", "du jiang yan"},
	{"都匀", "du yun"},
	{"都昌", "du chang"},
	{"六合", "lu he"},
	{"繁峙", "fan shi"},
	{"牟平", "mu ping"},
	{"枞阳", "zong yang"},
	{"宝坻", "bao di"},
	{"浚县", "xun xian"},
}

// words are the readings that apply anywhere in a name, not only at its start: 厦 is xia in 大厦 (a building) and
// 都 is du in a capital or a "都" district. Longer entries first is not needed: none is the start of another.
var words = []correction{
	{"大厦", "da xia"},
	{"商厦", "shang xia"},
	{"高厦", "gao xia"},
	{"广厦", "guang xia"},
	{"郫都", "pi du"},
	{"首都", "shou du"},
	{"古都", "gu du"},
	{"京都", "jing du"},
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
	for i := 0; i < len(rest); i++ {
		r := rest[i]
		if unicode.Is(unicode.Han, r) {
			if w, ok := wordAt(rest[i:]); ok {
				flush()
				tokens = append(tokens, strings.Fields(w.pinyin)...)
				i += len([]rune(w.prefix)) - 1
				continue
			}
		}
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

// wordAt is the entry of words that rest starts with.
func wordAt(rest []rune) (correction, bool) {
	for _, w := range words {
		if p := []rune(w.prefix); len(rest) >= len(p) && string(rest[:len(p)]) == w.prefix {
			return w, true
		}
	}
	return correction{}, false
}

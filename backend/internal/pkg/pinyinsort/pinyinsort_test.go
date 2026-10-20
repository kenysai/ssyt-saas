package pinyinsort

import (
	"sort"
	"strings"
	"testing"
)

func TestKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"上海", "shang hai"},
		{"厦门", "xia men"},
		{"长沙", "chang sha"},
		{"长春", "chang chun"},
		{"重庆", "chong qing"},
		{"成都", "cheng du"},
		{"佛山", "fo shan"},
		{"蚌埠", "beng bu"},
		{"六安", "lu an"},
		{"乐清", "yue qing"},
		{"东莞", "dong guan"},
		{"番禺", "pan yu"},
		{"单县", "shan xian"},
		{"莘县", "shen xian"},
		{"尉氏", "yu shi"},
		{"铅山", "yan shan"},
		{"吕梁", "lv liang"},
		{"厦门软件园", "xia men ruan jian yuan"}, // the correction applies to the leading characters
		{"  长沙 二部 ", "chang sha er bu"},
		{"Alpha", "alpha"},
		{"Alpha Office", "alpha office"},
		{"ＡＢＣ１２", "abc12"}, // full-width letters and digits are the ASCII ones
		{"A座", "a zuo"},
		{"T3航站楼", "t3 hang zhan lou"},
		{"2号楼", "2 hao lou"},
		{"(北京)", "bei jing"},
		{"", ""},
	}
	for _, c := range cases {
		if got := Key(c.in); got != c.want {
			t.Errorf("Key(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The order a list sorted by Key shows: pinyin order, polyphonic place names read as places, Latin names among the
// Chinese ones by their first letter, digits first.
func TestKeyOrder(t *testing.T) {
	names := []string{"郑州", "Beta", "长沙", "西安", "厦门", "上海", "深圳", "武汉", "长春", "Alpha", "重庆", "8号园区", "北京"}
	sort.SliceStable(names, func(i, j int) bool { return Key(names[i]) < Key(names[j]) })
	want := "8号园区|Alpha|北京|Beta|长春|长沙|重庆|上海|深圳|武汉|西安|厦门|郑州"
	if got := strings.Join(names, "|"); got != want {
		t.Fatalf("order = %s\nwant    %s", got, want)
	}
}

// Every correction is in the form Key reads: Han characters, one syllable of lower-case ASCII letters each.
func TestCorrectionsAreWellFormed(t *testing.T) {
	for _, c := range corrections {
		syllables := strings.Split(c.pinyin, " ")
		if len([]rune(c.prefix)) != len(syllables) {
			t.Errorf("%s: %d characters but %d syllables", c.prefix, len([]rune(c.prefix)), len(syllables))
		}
		for _, s := range syllables {
			if s == "" || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz") != "" {
				t.Errorf("%s: bad syllable %q", c.prefix, s)
			}
		}
	}
}

package resumetext

import (
	"strings"
	"testing"
)

const goodResume = "姓名：测试候选人\n手机：138-0000-0000\n求职意向：高级后端工程师\n工作经历：负责订单系统的架构设计与开发，主导微服务拆分。\n专业技能：熟练掌握 Go、Java、SQL，熟悉 Redis、Kafka、Docker。"

func TestIsGarbage(t *testing.T) {
	// what ledongthuc/pdf returns for chrome-single-column.pdf (unmapped glyphs shifted into Latin-1)
	noise := "uÏ÷gM\npc­óWHVWFDQGLGDWH#H[DPSOHFRPcQèû÷è\nñIFy[¦ëiÿcec`l.c¯¡âÿZ\\\nÈo9\nc#¿hc æpTì²lcjTã\në§9\níYc#¿T²[QJqcy[¦ëiÿ"
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"a real resume", goodResume, false},
		{"empty", "", true},
		{"under 20 characters", "张三 13800000000", true},
		{"unmapped glyph noise", noise, true},
		{"few meaningful words", strings.Repeat("a b c d e f g h ", 10), true},
		{"hash-like latin without Chinese, short", strings.Repeat("xK9 pQ2 ", 8) + "abc def ghi jkl mno pqr stu vwx yz1 abc", true},
		{"english resume is fine", strings.Repeat("Senior backend engineer with experience in Go and distributed systems. ", 20), false},
		// the rule rims lacks: a long text of mostly Latin-1 symbols passes the word count, not this
		{"long symbol noise with some words", strings.Repeat("abc def ghi jkl mno pqr stu vwx "+strings.Repeat("ÏÿÒÓ¦ë÷", 6)+"\n", 40), true},
	}
	for _, c := range cases {
		if got := IsGarbage(c.text); got != c.want {
			t.Errorf("%s: IsGarbage = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMinimalClean(t *testing.T) {
	in := "张三\r\n\r\n\r\n\r\n手机\n \nX\n1\n水\n--\n  \n\n\nend  \n"
	// blank runs merge into one; single non-Chinese characters ("X", "1") are dropped; a single Chinese
	// character ("水") stays; trailing spaces go
	want := "张三\n\n手机\n\n水\n--\n\nend\n"
	if got := MinimalClean(in); got != want {
		t.Errorf("MinimalClean = %q, want %q", got, want)
	}
	if MinimalClean("") != "" {
		t.Error("empty in, empty out")
	}
}

func TestNormalizeText(t *testing.T) {
	cases := map[string]string{
		"个\u2f08信息 \u2f64户 \u2f2f作经历": "个人信息 用户 工作经历",  // Kangxi radicals (U+2F08 ...) -> ordinary characters
		"姓名：张三，电话（138）":               "姓名：张三，电话（138）", // fullwidth punctuation is left alone
		"a\x00b\x07c\u200bd\ufeffe":   "abcde",
		"x\u00a0y":                    "x y",
		"a\r\nb\rc":                   "a\nb\nc",
		"tab\there":                   "tab\there",
		"\uf900":                      "\u8c48", // a CJK compatibility ideograph (U+F900) -> its unified form
	}
	for in, want := range cases {
		if got := NormalizeText(in); got != want {
			t.Errorf("NormalizeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTidyCapsTheText(t *testing.T) {
	got := Tidy(strings.Repeat("字", MaxTextRunes+500))
	if RuneLen(got) != MaxTextRunes {
		t.Errorf("runes = %d, want %d", RuneLen(got), MaxTextRunes)
	}
}

func TestClassify(t *testing.T) {
	if classify(goodResume) != qUsable || classify("") != qGarbage || classify("  \n ") != qGarbage || classify("张三") != qShort {
		t.Error("classify")
	}
}

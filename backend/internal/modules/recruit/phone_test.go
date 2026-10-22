package recruit

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := map[string]string{
		"13800000000":        "13800000000",
		"138-0000-0000":      "13800000000",
		" +86 138 0000 0000": "13800000000",
		"0086 13800000000":   "13800000000",
		"8613800000000":      "13800000000",
		"13800000000.0":      "13800000000",
		"013800000000":       "13800000000", // 12 digits with a leading 0
		"":                   "",
		"abc":                "",
		"未识别":                "",
		"0571-88888888":      "057188888888"[1:], // a landline: 12 digits, the leading 0 is dropped
	}
	for in, want := range cases {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStoredPhone(t *testing.T) {
	if p, ok := storedPhone(" 未识别 "); !ok || p != PlaceholderPhone {
		t.Errorf("placeholder: %q %v", p, ok)
	}
	if p, ok := storedPhone("138 0000 0000"); !ok || p != "13800000000" {
		t.Errorf("digits: %q %v", p, ok)
	}
	if _, ok := storedPhone("no digits"); ok {
		t.Error("a number with no digits must be refused")
	}
	long := "1234567890123456789012345678901234"
	if _, ok := storedPhone(long); ok {
		t.Error("more than 32 digits must be refused")
	}
}

func TestExtractMobileFromText(t *testing.T) {
	cases := map[string]string{
		"手机：13800000000":                   "13800000000",
		"电话 138-0000-0000，邮箱 a@b.com":      "13800000000",
		"138 0000 0000":                    "13800000000",
		"tel:(+86) 138 0000 0000":          "13800000000",
		"+86 138 0000 0000":                "13800000000",
		"+8613800000000":                   "13800000000",
		"0086 13800000000":                 "13800000000",
		"8613800000000":                    "13800000000",
		"身份证 110101199001011234":           "", // the digits inside a longer run are not a number
		"订单号 213800000000":                 "",
		"13800000000123":                   "",
		"联系：12800000000 或 13900000000":     "13900000000", // 128... is not a mobile prefix
		"手机1：13700000001 手机2：13800000002":  "13700000001", // the first
		"共 3 13800000000":                  "13800000000", // joining digit groups must not glue a stray digit on
		"1-3-8-0-0-0-0-0-0-0-0":            "13800000000",
		"年龄 25\n13800000000":               "13800000000", // a newline does not join digits
		"":                                 "",
		"no phone, only 2020.07 - 2023.05": "",
		"0571-88888888 / 13600000000":      "13600000000",
	}
	for in, want := range cases {
		if got := ExtractMobileFromText(in); got != want {
			t.Errorf("ExtractMobileFromText(%q) = %q, want %q", in, got, want)
		}
	}
}

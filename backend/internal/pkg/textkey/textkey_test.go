package textkey

import "testing"

var (
	nbsp    = string(rune(0x00A0))
	emSpace = string(rune(0x2003))
	ideoSp  = string(rune(0x3000)) // full-width space
	zwsp    = string(rune(0x200B)) // zero-width space: NOT whitespace for unicode.IsSpace
)

func TestKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"北京", "北京"},
		{" 北 京 ", "北京"},
		{"北" + ideoSp + "京", "北京"},
		{"北" + nbsp + "京", "北京"},
		{"北" + emSpace + "京", "北京"},
		{"北\t京\n", "北京"},
		{"New York", "newyork"},
		{"NEW  YORK", "newyork"},
		{"北" + zwsp + "京", "北" + zwsp + "京"},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := Key(c.in); got != c.want {
			t.Errorf("Key(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if Key("Shang Hai") != Key("shanghai") || Key("上海") == Key("北京") {
		t.Fatal("Key must treat case and spacing variants as one city and different cities as different")
	}
}

func TestClean(t *testing.T) {
	cases := []struct{ in, want string }{
		{"北京", "北京"},
		{"  北京 ", "北京"},
		{nbsp + "New" + nbsp + " " + emSpace + "York" + ideoSp, "New York"},
		{"a\t\nb", "a b"},
		{nbsp + ideoSp, ""},
		{"北" + zwsp + "京", "北" + zwsp + "京"},
		{"", ""},
	}
	for _, c := range cases {
		if got := Clean(c.in); got != c.want {
			t.Errorf("Clean(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// cleaning never changes the key
	for _, c := range cases {
		if Key(Clean(c.in)) != Key(c.in) {
			t.Errorf("Key(Clean(%q)) != Key(%q)", c.in, c.in)
		}
	}
}

func TestSQL(t *testing.T) {
	if got := SQL("e.base_city"); got != "text_key(e.base_city)" {
		t.Fatal(got)
	}
}

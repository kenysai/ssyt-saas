package basecity

import "testing"

func TestKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"北京", "北京"},
		{" 北 京 ", "北京"},
		{"北　京", "北京"}, // full-width space
		{"北\t京\n", "北京"},
		{"New York", "newyork"},
		{"NEW  YORK", "newyork"},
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

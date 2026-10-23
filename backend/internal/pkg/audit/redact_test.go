package audit

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func TestRedactQuerySecrets(t *testing.T) {
	q := "token=abc123&password=hunter2&code=XYZ&msg_signature=sig1&echostr=zzz&state=st&api_key=k&apiKey=k2&Authorization=Bearer+x&page=2"
	got := RedactQuery(q)
	for _, leaked := range []string{"abc123", "hunter2", "XYZ", "sig1", "zzz", "st&", "=k&", "k2", "Bearer"} {
		if strings.Contains(got, leaked) {
			t.Errorf("query still contains %q: %s", leaked, got)
		}
	}
	if !strings.Contains(got, "page=2") {
		t.Errorf("harmless parameters must stay: %s", got)
	}
	if strings.Count(got, "%5Bredacted%5D") != 9 {
		t.Errorf("want 9 redacted values, got %s", got)
	}
}

func TestRedactQueryKeepsSearchKeywordsAndIDs(t *testing.T) {
	// "key" and "sig" must not catch keyword, assignee_id or design_id: only whole words count
	got := RedactQuery("keyword=张三&assignee_id=7&search=abc&q=hello")
	for _, want := range []string{"assignee_id=7", "search=abc", "q=hello"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	v, _ := url.ParseQuery(got)
	if v.Get("keyword") != "张三" {
		t.Errorf("a search keyword is meant to be kept, got %q", v.Get("keyword"))
	}
}

func TestRedactQueryMasksPhonesAndPersonalValues(t *testing.T) {
	v, _ := url.ParseQuery(RedactQuery("phone=13812345678&keyword=13987654321&email=zhang.san@example.com&id_card=110101199003071234&mobile=abc"))
	if v.Get("phone") != "138****5678" {
		t.Errorf("phone: %q", v.Get("phone"))
	}
	if v.Get("keyword") != "139****4321" {
		t.Errorf("a phone number typed in a search box is masked too: %q", v.Get("keyword"))
	}
	if v.Get("email") != "z***@example.com" {
		t.Errorf("email: %q", v.Get("email"))
	}
	if strings.Contains(v.Get("id_card"), "19900307") {
		t.Errorf("id card: %q", v.Get("id_card"))
	}
	if v.Get("mobile") == "abc" {
		t.Errorf("a value under a phone key is masked even when it is not digits: %q", v.Get("mobile"))
	}
}

func TestRedactQueryLimits(t *testing.T) {
	long := strings.Repeat("字", 300)
	v, _ := url.ParseQuery(RedactQuery("q=" + url.QueryEscape(long)))
	if utf8.RuneCountInString(v.Get("q")) != 100 {
		t.Errorf("values are cut to 100 characters, got %d", utf8.RuneCountInString(v.Get("q")))
	}
	var parts []string
	for i := 0; i < 50; i++ {
		parts = append(parts, "p"+string(rune('a'+i%26))+string(rune('a'+i/26))+"=1")
	}
	if n := strings.Count(RedactQuery(strings.Join(parts, "&")), "="); n != 20 {
		t.Errorf("at most 20 parameters are kept, got %d", n)
	}
	if got := RedactQuery(strings.Repeat("k=v&", 5) + "x=" + strings.Repeat("y", 90)); len([]rune(got)) > 1000 {
		t.Errorf("query longer than the column: %d", len(got))
	}
	if RedactQuery("") != "" {
		t.Error("empty stays empty")
	}
}

func TestRedactQueryNeverProducesInvalidText(t *testing.T) {
	got := RedactQuery("q=%ff%fe&r=a%00b")
	if !utf8.ValidString(got) || strings.ContainsRune(got, 0) {
		t.Errorf("invalid text in %q", got)
	}
	if v, _ := url.ParseQuery(got); strings.ContainsRune(v.Get("r"), 0) {
		t.Errorf("NUL survived: %q", v.Get("r"))
	}
}

func TestRedactPath(t *testing.T) {
	p, id := RedactPath("/api/auth/activate/:token/finish", gin.Params{{Key: "token", Value: "SECRETLINK"}})
	if strings.Contains(p, "SECRETLINK") || p != "/api/auth/activate/[redacted]/finish" {
		t.Errorf("activation token must be redacted: %s", p)
	}
	if id != "" {
		t.Errorf("a secret first parameter is not the resource id: %q", id)
	}
	p, id = RedactPath("/api/employees/:id/departments/:dept_id", gin.Params{{Key: "id", Value: "12"}, {Key: "dept_id", Value: "3"}})
	if p != "/api/employees/12/departments/3" || id != "12" {
		t.Errorf("got %s %s", p, id)
	}
}

func TestRedactDetails(t *testing.T) {
	d := RedactDetails(map[string]any{
		"attempted_username": "alice", "password": "hunter2", "new_password": "x", "Token": "t", "resume_text": "long resume",
		"signature": "SIGVALUE", "assertion": "ASSERTVALUE", "count": 3, "ok": true, "tags": []string{"a", "b"}, "nested": map[string]any{"a": 1},
		"api_secret": "s", "avatar": "data:...", "id_card": "1101",
	})
	raw, _ := json.Marshal(d)
	for _, leaked := range []string{"hunter2", "long resume", `"t"`, "SIGVALUE", "ASSERTVALUE", "data:"} {
		if strings.Contains(string(raw), leaked) {
			t.Errorf("details leak %q: %s", leaked, raw)
		}
	}
	if d["attempted_username"] != "alice" || d["count"] != 3 || d["ok"] != true {
		t.Errorf("harmless details must stay: %v", d)
	}
	if _, ok := d["nested"]; ok {
		t.Error("only basic values are kept")
	}
}

func TestRedactDetailsLimits(t *testing.T) {
	d := RedactDetails(map[string]any{"s": strings.Repeat("x", 500)})
	if len(d["s"].(string)) != 200 {
		t.Errorf("strings are cut to 200, got %d", len(d["s"].(string)))
	}
	big := map[string]any{}
	for i := 0; i < 40; i++ {
		big[strings.Repeat("k", 10)+string(rune('a'+i%26))+string(rune('A'+i/26))] = strings.Repeat("v", 200)
	}
	d = RedactDetails(big)
	if d["truncated"] != true || len(d) != 1 {
		t.Errorf("more than 4 KB of details is replaced by a marker: %v", len(d))
	}
	if RedactDetails(nil) != nil {
		t.Error("no details stays nil")
	}
}

func TestMaskNumbers(t *testing.T) {
	cases := map[string]string{
		"13812345678":          "138****5678",
		"call 13812345678 now": "call 138****5678 now",
		"1234567":              "1***67",
		"123456":               "123456", // too short to be a phone number
		"110101199003071234":   "110****1234",
	}
	for in, want := range cases {
		if got := MaskNumbers(in); got != want {
			t.Errorf("MaskNumbers(%q) = %q, want %q", in, got, want)
		}
	}
}

// A phone number typed with separators is as much a phone number as one without: the digit run of the audit mask
// must not be broken by spaces, hyphens, dots or a +86 prefix; ordinary short numbers, ids and dates stay readable.
func TestRedactQueryMasksSeparatedPhones(t *testing.T) {
	for _, q := range []string{"138-0000-1111", "138 0000 1111", "138.0000.1111", "+86 138 0000 1111", "+86-138-0000-1111", "86 138-0000-1111", "(138)0000-1111"} {
		got := RedactQuery("q=" + url.QueryEscape(q))
		if strings.Contains(got, "0000") { // the middle four digits; the first three and the last four are what a mask keeps
			t.Errorf("%q leaked in the audit query: %s", q, got)
		}
	}
	// text around the number stays; the number inside is masked
	if got, _ := url.ParseQuery(RedactQuery("q=" + url.QueryEscape("张三 138-0000-1111 后端"))); got.Get("q") != "张三 138****1111 后端" {
		t.Errorf("number inside a sentence: %q", got.Get("q"))
	}
	for _, q := range []string{"assignee_id=7", "page=12", "from=2024-01-15&to=2024-12-31", "q=2024 1 15", "q=123 456", "id=a-1-2-3", "q=v1.2.3"} {
		want, _ := url.ParseQuery(q)
		if got, _ := url.ParseQuery(RedactQuery(q)); got.Encode() != want.Encode() {
			t.Errorf("%q was changed: %s", q, RedactQuery(q))
		}
	}
}

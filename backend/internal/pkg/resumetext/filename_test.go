package resumetext

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"简历.pdf":                        "简历.pdf",
		"张三 的简历 (2).docx":               "张三 的简历 (2).docx",
		"../../etc/passwd":              "passwd",
		`C:\fakepath\resume.pdf`:        "resume.pdf",
		"a/b\\c/d.txt":                  "d.txt",
		"resume\u202efdp.exe":           "resumefdp.exe", // the right-to-left override is dropped
		"re\u200bsu\u200dme.pdf":        "resume.pdf",
		"a\x00b\r\nc\td.pdf":            "abcd.pdf",
		"  ..hidden.pdf  ":              "hidden.pdf",
		`we"ird<na>me|*?:.pdf`:          "we_ird_na_me____.pdf",
		"":                              "resume",
		"..":                            "resume",
		"/":                             "resume",
		"\x00\x01":                      "resume",
		"bad\xff\xfeutf8.pdf":           "badutf8.pdf",
		"report\u2028line\u2029sep.pdf": "reportlinesep.pdf",
	}
	for in, want := range cases {
		if got := SanitizeFilename(in); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizeFilenameLength(t *testing.T) {
	long := strings.Repeat("长", 400) + ".pdf"
	got := SanitizeFilename(long)
	if utf8.RuneCountInString(got) != MaxFilenameRunes || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("got %d runes %q", utf8.RuneCountInString(got), got[len(got)-10:])
	}
	// a huge "extension" is not kept whole
	got = SanitizeFilename("a." + strings.Repeat("x", 500))
	if utf8.RuneCountInString(got) > MaxFilenameRunes {
		t.Errorf("%d runes", utf8.RuneCountInString(got))
	}
}

func TestContentDisposition(t *testing.T) {
	got := ContentDisposition("张三 简历.pdf")
	want := `attachment; filename="__ __.pdf"; filename*=UTF-8''%E5%BC%A0%E4%B8%89%20%E7%AE%80%E5%8E%86.pdf`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := ContentDisposition("plain.docx"); got != `attachment; filename="plain.docx"; filename*=UTF-8''plain.docx` {
		t.Errorf("got %s", got)
	}
	// nothing in a name can end the quoted string or start a second header
	hostile := ContentDisposition("x\"; filename=evil.exe\r\nSet-Cookie: a=b.pdf")
	if strings.ContainsAny(hostile, "\r\n") || strings.Count(hostile, `"`) != 2 || strings.Contains(hostile, "evil.exe\"") {
		t.Errorf("hostile name broke the header: %q", hostile)
	}
}

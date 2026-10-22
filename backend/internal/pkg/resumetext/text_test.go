package resumetext

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

func TestPlainTextEncodings(t *testing.T) {
	body := "姓名：测试候选人\n手机：138-0000-0000\n求职意向：高级后端工程师\n专业技能：熟练掌握 Go、Java、SQL，熟悉 Redis、Kafka。\n"
	gbk, _ := simplifiedchinese.GB18030.NewEncoder().String(body)
	u16, _ := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().String(body)
	u16be, _ := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewEncoder().String(body)
	for name, data := range map[string][]byte{
		"utf-8":      []byte(body),
		"utf-8 bom":  append([]byte{0xEF, 0xBB, 0xBF}, body...),
		"gb18030":    []byte(gbk),
		"utf-16 le":  []byte(u16),
		"utf-16 be":  []byte(u16be),
		"crlf lines": []byte(strings.ReplaceAll(body, "\n", "\r\n")),
	} {
		t.Run(name, func(t *testing.T) {
			text, err := Extract(".TXT", data)
			if err != nil {
				t.Fatal(err)
			}
			mustContain(t, text, "姓名：测试候选人", "138-0000-0000", "熟练掌握 Go、Java、SQL")
			if strings.ContainsAny(text, "\r\ufeff\ufffd") {
				t.Errorf("stray characters in %q", text)
			}
		})
	}
}

func TestPlainTextEdgeCases(t *testing.T) {
	if _, err := Extract(".txt", []byte("  \n\n \t ")); !errors.Is(err, ErrUnreadable) {
		t.Errorf("blank text: err = %v, want ErrUnreadable", err)
	}
	if text, err := Extract(".txt", []byte("张三 Java")); err != nil || text != "张三 Java" {
		t.Errorf("a short text comes back as it is: %q, %v", text, err)
	}
	if _, err := Extract(".xyz", []byte("data")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("err = %v", err)
	}
	if _, err := (&Extractor{}).Extract(context.Background(), KindPNG, []byte("x")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("a picture has no text: err = %v", err)
	}
}

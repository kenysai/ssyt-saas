package resumetext

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"`

func docxOf(parts map[string]string) []byte {
	zb := newZip(&bytes.Buffer{})
	zb.add("[Content_Types].xml", []byte("<Types/>"))
	for name, body := range parts {
		zb.add(name, []byte(body))
	}
	return zb.close()
}

func TestDocxGolden(t *testing.T) {
	cases := []struct {
		file  string
		wants []string
	}{
		{"resume-single-column.docx", []string{"测试候选人", "138-0000-0000", "test.candidate@example.com", "高级后端工程师",
			"示例科技有限公司", "接口 P99 延迟由 800ms 降至 120ms", "智能风控平台", "熟练掌握 Go、Java、SQL"}},
		{"resume-two-column.docx", []string{"测试人员乙", "+86 139 0000 0001", "产品经理（B 端 SaaS）", "个人信息", "逻辑清晰", "样例师范大学"}},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			text, err := (&Extractor{}).Extract(context.Background(), KindDOCX, golden(t, c.file))
			if err != nil {
				t.Fatal(err)
			}
			mustContain(t, text, c.wants...)
			if strings.Contains(text, "<w:") || strings.Contains(text, "xmlns") {
				t.Errorf("markup leaked into the text:\n%s", text)
			}
		})
	}
}

func TestDocxStructure(t *testing.T) {
	doc := `<w:document ` + wNS + `><w:body>
<w:p><w:r><w:t>姓名</w:t></w:r><w:r><w:tab/></w:r><w:r><w:t xml:space="preserve">测试 乙</w:t></w:r></w:p>
<w:p><w:r><w:t>第一行</w:t><w:br/><w:t>第二行</w:t></w:r></w:p>
<w:p><w:del><w:r><w:delText>已删除的内容</w:delText></w:r></w:del><w:r><w:instrText> HYPERLINK "http://x" </w:instrText></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>左格</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>右格</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
<w:p><mc:AlternateContent><mc:Choice Requires="wps"><w:r><w:drawing><wps:txbx><w:txbxContent><w:p><w:r><w:t>文本框内容</w:t></w:r></w:p></w:txbxContent></wps:txbx></w:drawing></w:r></mc:Choice>
<mc:Fallback><w:r><w:pict><w:txbxContent><w:p><w:r><w:t>文本框内容</w:t></w:r></w:p></w:txbxContent></w:pict></w:r></mc:Fallback></mc:AlternateContent></w:p>
</w:body></w:document>`
	header := `<w:hdr ` + wNS + `><w:p><w:r><w:t>页眉：手机 13800000000</w:t></w:r></w:p></w:hdr>`
	data := docxOf(map[string]string{"word/document.xml": doc, "word/header1.xml": header, "word/footer1.xml": `<w:ftr ` + wNS + `><w:p><w:r><w:t>页脚不要</w:t></w:r></w:p></w:ftr>`})
	text, err := extractDocx(data)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, text, "姓名\t测试 乙", "第一行\n第二行", "左格\t右格\n", "页眉：手机 13800000000", "文本框内容")
	if strings.Count(text, "文本框内容") != 1 {
		t.Errorf("a text box appears once in the file as Choice and once as Fallback; got it %d times:\n%s", strings.Count(text, "文本框内容"), text)
	}
	for _, not := range []string{"已删除的内容", "HYPERLINK", "页脚不要"} {
		if strings.Contains(text, not) {
			t.Errorf("%q must not be in the text:\n%s", not, text)
		}
	}
	if strings.Index(text, "页眉") > strings.Index(text, "姓名") {
		t.Error("the header comes before the body")
	}
}

func TestDocxBombsAndDamage(t *testing.T) {
	t.Run("the archive unpacks to more than the cap in total", func(t *testing.T) {
		// the body itself is small; the rest of the archive is what pushes it over
		zb := newZip(&bytes.Buffer{})
		zb.add("word/document.xml", []byte("<w:document "+wNS+"><w:body><w:p><w:r><w:t>text</w:t></w:r></w:p></w:body></w:document>"))
		zb.add("word/media/image1.bin", bytes.Repeat([]byte{'x'}, 2048))
		data := zb.close()
		if _, err := extractDocxLimit(data, 1024); !errors.Is(err, ErrUnreadable) {
			t.Errorf("err = %v, want ErrUnreadable", err)
		}
		if text, err := extractDocxLimit(data, 1<<20); err != nil || !strings.Contains(text, "text") {
			t.Errorf("under the cap it reads fine: %q, %v", text, err)
		}
	})
	t.Run("a header that claims more than the cap", func(t *testing.T) {
		zb := newZip(&bytes.Buffer{})
		zb.rawLiar("word/document.xml", MaxDocxUncompressed+1, ' ', 10)
		if _, err := extractDocx(zb.close()); !errors.Is(err, ErrUnreadable) {
			t.Errorf("err = %v, want ErrUnreadable", err)
		}
	})
	t.Run("really unpacks to over the cap while the header claims little", func(t *testing.T) {
		zb := newZip(&bytes.Buffer{})
		const limit = 1 << 20
		zb.rawLiar("word/document.xml", 100, ' ', limit+(1<<20))
		if _, err := extractDocxLimit(zb.close(), limit); !errors.Is(err, ErrUnreadable) {
			t.Errorf("err = %v, want ErrUnreadable (the limit is on what is really read)", err)
		}
	})
	t.Run("many small files", func(t *testing.T) {
		zb := newZip(&bytes.Buffer{})
		zb.add("word/document.xml", []byte("<w:document "+wNS+"/>"))
		for i := 0; i <= MaxZipEntries; i++ {
			zb.add("x/"+strings.Repeat("a", 3)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26)), nil)
		}
		if _, err := extractDocx(zb.close()); !errors.Is(err, ErrUnreadable) {
			t.Errorf("err = %v, want ErrUnreadable", err)
		}
	})
	t.Run("no document.xml, broken xml, not a zip", func(t *testing.T) {
		for name, data := range map[string][]byte{
			"no body":    docxOf(map[string]string{"word/other.xml": "<a/>"}),
			"broken xml": docxOf(map[string]string{"word/document.xml": "<w:document " + wNS + "><w:p><w:t>abc"}),
			"not a zip":  []byte("this is not a zip file at all"),
		} {
			if _, err := extractDocx(data); !errors.Is(err, ErrUnreadable) {
				t.Errorf("%s: err = %v, want ErrUnreadable", name, err)
			}
		}
	})
	t.Run("a document with no text is unreadable through Extract", func(t *testing.T) {
		data := docxOf(map[string]string{"word/document.xml": "<w:document " + wNS + "><w:body><w:p/></w:body></w:document>"})
		if _, err := (&Extractor{}).Extract(context.Background(), KindDOCX, data); !errors.Is(err, ErrUnreadable) {
			t.Errorf("err = %v, want ErrUnreadable", err)
		}
	})
}

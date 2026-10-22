package resumetext

import (
	"context"
	"errors"
	"testing"
)

func TestDocGoldenWithAntiword(t *testing.T) {
	e := NewExtractor()
	needTool(t, e.Antiword, "antiword")
	text, err := e.Extract(context.Background(), KindDOC, golden(t, "resume-single-column.doc"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, text, "测试候选人", "138-0000-0000", "test.candidate@example.com", "高级后端工程师", "示例科技有限公司", "智能风控平台", "熟练掌握 Go、Java、SQL")
}

func TestDocConversionFailures(t *testing.T) {
	data := golden(t, "resume-single-column.doc")
	ctx := context.Background()
	for name, e := range map[string]*Extractor{
		"no converter installed":   {},
		"converter crashes":        {Antiword: fakeTool(t, "cat >/dev/null; echo 'is not a Word Document' >&2; exit 1")},
		"converter prints nothing": {Antiword: fakeTool(t, "cat >/dev/null")},
		"converter prints noise":   {Antiword: printing(t, "Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë Ï÷ÿ¦ë")},
	} {
		if _, err := e.Extract(ctx, KindDOC, data); !errors.Is(err, ErrDocConversion) {
			t.Errorf("%s: err = %v, want ErrDocConversion", name, err)
		}
	}
}

func TestDocUsesTheConverterOutput(t *testing.T) {
	e := &Extractor{Antiword: printing(t, usableText)}
	text, err := e.Extract(context.Background(), KindDOC, golden(t, "resume-single-column.doc"))
	if err != nil || text != usableText {
		t.Errorf("text = %q, err = %v", text, err)
	}
}

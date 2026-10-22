package resumetext

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// The golden samples are synthetic resumes (no real person) made by different producers; see testdata/README.md.
// What they show, and why the extractor has two engines:
//   - chrome-single-column.pdf: the Go reader returns noise, pdftotext is right;
//   - chrome-two-column.pdf: the Go reader returns Kangxi-radical text ("⼈"), pdftotext ordinary characters;
//   - cjk-predefined-cmap.pdf: non-embedded STSong-Light with a predefined CMap, needs poppler-data;
//   - scanned-image-only.pdf: only a picture, no text layer.

func TestPDFGoldenWithPoppler(t *testing.T) {
	e := NewExtractor()
	needTool(t, e.Pdftotext, "pdftotext")
	cases := []struct {
		file  string
		wants []string
	}{
		{"chrome-single-column.pdf", []string{"测试候选人", "138-0000-0000", "test.candidate@example.com", "高级后端工程师",
			"示例科技有限公司", "Go、gRPC、Kafka", "智能风控平台", "熟练掌握 Go、Java、SQL"}},
		{"chrome-two-column.pdf", []string{"测试人员乙", "+86 139 0000 0001", "产品经理（B 端 SaaS）", "个人信息",
			"示例互联网公司", "逻辑清晰", "样例师范大学"}},
		{"cjk-predefined-cmap.pdf", []string{"测试候选人乙", "137-0000-0002", "cjk.sample@example.com", "高级测试工程师", "熟悉 Python、Java、Selenium"}},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			text, err := e.Extract(context.Background(), KindPDF, golden(t, c.file))
			if err != nil {
				t.Fatal(err)
			}
			mustContain(t, text, c.wants...)
			if hasKangxi(text) {
				t.Errorf("a Kangxi radical is left in the text:\n%s", text)
			}
			if IsGarbage(text) || RuneLen(text) < MinTextRunes {
				t.Errorf("the extraction is not usable text:\n%s", text)
			}
		})
	}
}

func TestScannedPDFIsUnreadableWithEveryEngine(t *testing.T) {
	data := golden(t, "scanned-image-only.pdf")
	if _, err := (&Extractor{}).Extract(context.Background(), KindPDF, data); !errors.Is(err, ErrUnreadable) {
		t.Errorf("Go reader only: err = %v, want ErrUnreadable", err)
	}
	e := NewExtractor()
	needTool(t, e.Pdftotext, "pdftotext")
	if _, err := e.Extract(context.Background(), KindPDF, data); !errors.Is(err, ErrUnreadable) {
		t.Errorf("with pdftotext: err = %v, want ErrUnreadable", err)
	}
}

// With no external tool the Go reader is all there is. It must still never hand noise on as a resume, and what
// it can read must be normalised.
func TestGoReaderAloneNeverReturnsNoise(t *testing.T) {
	e := &Extractor{}
	for _, f := range []string{"chrome-single-column.pdf", "chrome-two-column.pdf", "cjk-predefined-cmap.pdf"} {
		text, err := e.Extract(context.Background(), KindPDF, golden(t, f))
		switch {
		case errors.Is(err, ErrUnreadable):
			t.Logf("%s: the Go reader cannot read it (known limitation; poppler can)", f)
		case err != nil:
			t.Errorf("%s: %v", f, err)
		default:
			if classify(text) != qUsable && RuneLen(text) >= MinTextRunes {
				t.Errorf("%s: returned noise as text:\n%s", f, text)
			}
		}
	}
}

func TestGoReaderResultIsNormalised(t *testing.T) {
	text, err := (&Extractor{}).Extract(context.Background(), KindPDF, golden(t, "chrome-two-column.pdf"))
	if err != nil {
		t.Fatalf("the Go reader reads this sample: %v", err)
	}
	mustContain(t, text, "个人信息", "测试人员乙", "逻辑清晰", "工作经历")
	if hasKangxi(text) {
		t.Errorf("Kangxi radicals were not normalised:\n%s", text)
	}
}

func TestSamplePDFStillReadable(t *testing.T) {
	data, err := os.ReadFile("testdata/sample.pdf")
	if err != nil {
		t.Fatal(err)
	}
	text, err := Extract(".pdf", data)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, text, "Hello Resume")
	if RuneLen(text) >= MinTextRunes {
		t.Errorf("a one-line PDF is below MinTextRunes (the caller says too short), got %d", RuneLen(text))
	}
}

// printing fake: pdftotext that writes the given text whatever it is fed.
func printing(t *testing.T, text string) string {
	t.Helper()
	return fakeTool(t, "cat >/dev/null\nprintf '%s' '"+strings.ReplaceAll(text, "'", "'\\''")+"'")
}

const usableText = "测试候选人\n手机：138-0000-0000\n求职意向：高级后端工程师\n工作经历：负责订单系统的架构设计与开发，主导微服务拆分与重构。\n专业技能：熟练掌握 Go、Java、SQL，熟悉 Redis、Kafka、Docker。"

func TestEngineOrderAndFallback(t *testing.T) {
	two := golden(t, "chrome-two-column.pdf") // what the Go reader can read: "测试人员乙"
	ctx := context.Background()

	// pdftotext usable: its text is taken, the Go reader is not consulted
	e := &Extractor{Pdftotext: printing(t, usableText)}
	text, err := e.Extract(ctx, KindPDF, two)
	if err != nil || !strings.Contains(text, "测试候选人") || strings.Contains(text, "测试人员乙") {
		t.Fatalf("usable pdftotext output not taken: %q, %v", text, err)
	}

	// pdftotext returns noise: the Go reader's text is taken
	e = &Extractor{Pdftotext: printing(t, "uÏ÷gM pc­óWHVWFDQGLGDWH#H[DPSOHFRP cQèû÷è ñIFy[¦ëiÿcec`l.c¯¡âÿZ\\ Èo9 c#¿hc æpTì²lcjTã")}
	if text, err = e.Extract(ctx, KindPDF, two); err != nil || !strings.Contains(text, "测试人员乙") {
		t.Fatalf("fallback to the Go reader failed: %q, %v", text, err)
	}

	// pdftotext crashes: same
	e = &Extractor{Pdftotext: fakeTool(t, "exit 3")}
	if text, err = e.Extract(ctx, KindPDF, two); err != nil || !strings.Contains(text, "测试人员乙") {
		t.Fatalf("fallback after a crash failed: %q, %v", text, err)
	}

	// pdftotext hangs: killed at the deadline, then the Go reader
	e = &Extractor{Pdftotext: fakeTool(t, "sleep 30"), Timeout: 300 * time.Millisecond}
	start := time.Now()
	if text, err = e.Extract(ctx, KindPDF, two); err != nil || !strings.Contains(text, "测试人员乙") {
		t.Fatalf("fallback after a hang failed: %q, %v", text, err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the hanging converter was not stopped at the deadline (%v)", time.Since(start))
	}

	// both engines find only noise: unreadable
	scan := golden(t, "scanned-image-only.pdf")
	e = &Extractor{Pdftotext: printing(t, strings.Repeat("Ï÷ÿ¦ë ", 12))}
	if _, err = e.Extract(ctx, KindPDF, scan); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}

	// pdftotext finds a few real words, the Go reader nothing: the short text is returned for the caller to judge
	e = &Extractor{Pdftotext: printing(t, "张三 13800000000 Java")}
	if text, err = e.Extract(ctx, KindPDF, scan); err != nil || RuneLen(text) >= MinTextRunes || text == "" {
		t.Fatalf("a short real text should come back as it is: %q, %v", text, err)
	}
}

func TestDamagedPDFNeverPanics(t *testing.T) {
	good := golden(t, "chrome-two-column.pdf")
	for name, data := range map[string][]byte{
		"truncated":   good[:len(good)/2],
		"header only": []byte("%PDF-1.4\n"),
		"zeros":       make([]byte, 4096),
		"mangled":     append(append([]byte{}, good[:200]...), []byte(strings.Repeat("\x00\xff", 3000))...),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := (&Extractor{}).Extract(context.Background(), KindPDF, data)
			if err != nil && !errors.Is(err, ErrUnreadable) {
				t.Errorf("err = %v, want nil or ErrUnreadable", err)
			}
		})
	}
}

func TestToolRunsWithArgsStdinAndNoServerEnvironment(t *testing.T) {
	t.Setenv("DGT_SECRET_FOR_TEST", "leak")
	tool := fakeTool(t, `echo "args: $*"; echo "env: [$DGT_SECRET_FOR_TEST]"; cat`)
	out, err := (&Extractor{}).run(context.Background(), tool, []string{"-a", "b c"}, []byte("stdin text"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	mustContain(t, got, "args: -a b c", "env: []", "stdin text")
}

func TestToolOutputIsCapped(t *testing.T) {
	tool := fakeTool(t, `yes | head -c 20000000`)
	out, err := (&Extractor{}).run(context.Background(), tool, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != maxToolOutput {
		t.Errorf("output = %d bytes, want it capped at %d", len(out), maxToolOutput)
	}
}

func TestToolIsStoppedWhenTheCallerCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	_, err := (&Extractor{Timeout: time.Minute}).run(ctx, fakeTool(t, "sleep 30"), nil, nil)
	if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}

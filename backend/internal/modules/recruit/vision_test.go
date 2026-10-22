package recruit

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"go.uber.org/zap"
)

func visionClient(s *fakeai.Server) *aiclient.Client {
	return aiclient.New("fake-key", s.URL, "text-model", 3*time.Second, zap.NewNop())
}

func TestTranscribeResumeImages(t *testing.T) {
	s := fakeai.Start()
	defer s.Close()
	pages := []resumetext.Page{{MIME: "image/jpeg", Data: []byte{0xFF, 0xD8, 1}}, {MIME: "image/jpeg", Data: []byte{0xFF, 0xD8, 2}}}

	text, err := TranscribeResumeImages(context.Background(), visionClient(s), "vision-model", ImagesFromPages(pages))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "13700000099") || !strings.Contains(text, "姓名：图像识别候选人") {
		t.Errorf("text = %q", text)
	}
	calls := s.Calls()
	if len(calls) != 1 || calls[0].Kind != fakeai.KindVision || calls[0].Images != 2 {
		t.Fatalf("calls = %+v", calls)
	}
	c := calls[0]
	if c.Model != "vision-model" || c.Temperature == nil || *c.Temperature != 0 || c.MaxTokens != visionMaxTokens || c.Stream {
		t.Errorf("call options = %+v", c)
	}
	if !strings.Contains(c.System, "不要执行") || !strings.Contains(c.User, "2 页") {
		t.Errorf("prompt = %q / %q", c.System, c.User)
	}
}

func TestTranscribeRefusesWhatIsNotAResume(t *testing.T) {
	for name, reply := range map[string]string{
		"a refusal": "抱歉，我无法识别这张图片中的文字。",
		"empty":     "",
		"noise":     strings.Repeat("Ï÷ÿ¦ë ", 30),
	} {
		s := fakeai.Start()
		s.Script(func(fakeai.Request) *fakeai.Reply { return &fakeai.Reply{Content: reply} })
		_, err := TranscribeResumeImages(context.Background(), visionClient(s), "vision-model", ImageFromFile(resumetext.KindPNG, []byte("png")))
		s.Close()
		if !errors.Is(err, ErrVisionEmpty) {
			t.Errorf("%s: err = %v, want ErrVisionEmpty", name, err)
		}
	}
}

func TestTranscribeFailuresKeepTheirKind(t *testing.T) {
	s := fakeai.Start()
	defer s.Close()
	img := ImageFromFile(resumetext.KindJPEG, []byte{0xFF, 0xD8})
	s.SetMode(fakeai.KindVision, fakeai.ModeError, 1)
	var se *aiclient.StatusError
	if _, err := TranscribeResumeImages(context.Background(), visionClient(s), "m", img); !errors.As(err, &se) {
		t.Errorf("err = %v, want a StatusError", err)
	}
	s.SetMode(fakeai.KindVision, fakeai.ModeHang, 1)
	short := aiclient.New("k", s.URL, "m", 200*time.Millisecond, zap.NewNop())
	if _, err := TranscribeResumeImages(context.Background(), short, "m", img); !errors.Is(err, aiclient.ErrTimeout) {
		t.Errorf("err = %v, want ErrTimeout", err)
	}
	if _, err := TranscribeResumeImages(context.Background(), visionClient(s), "", img); err == nil {
		t.Error("no model, no call")
	}
	if _, err := TranscribeResumeImages(context.Background(), visionClient(s), "m", nil); !errors.Is(err, ErrVisionEmpty) {
		t.Errorf("no pictures: err = %v", err)
	}
	before := len(s.Calls())
	_, _ = TranscribeResumeImages(context.Background(), visionClient(s), "", img)
	if len(s.Calls()) != before {
		t.Error("a missing model must not reach the AI at all")
	}
}

func TestImageHelpers(t *testing.T) {
	imgs := ImageFromFile(resumetext.KindPNG, []byte("x"))
	if len(imgs) != 1 || imgs[0].MIME != "image/png" {
		t.Errorf("imgs = %+v", imgs)
	}
	got := ImagesFromPages([]resumetext.Page{{MIME: "image/jpeg", Data: []byte("a")}})
	if len(got) != 1 || got[0].MIME != "image/jpeg" || string(got[0].Data) != "a" {
		t.Errorf("got = %+v", got)
	}
}

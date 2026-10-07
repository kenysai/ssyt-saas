package report

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeStreamer struct {
	configured  bool
	chunks      []string
	err         error
	gotUser     string
	onChunkHook func(i int)
}

func (f *fakeStreamer) Configured() bool { return f.configured }
func (f *fakeStreamer) ChatStream(ctx context.Context, tag, system, user string, temp float64, onChunk func(string)) error {
	f.gotUser = user
	for i, c := range f.chunks {
		onChunk(c)
		if f.onChunkHook != nil {
			f.onChunkHook(i)
		}
	}
	return f.err
}

func newTestInsight(f chatStreamer) *InsightService {
	s := NewInsightService(f)
	s.chunkDelay = 0
	return s
}

func collect(t *testing.T, s *InsightService, ctx context.Context) ([]InsightEvent, error) {
	t.Helper()
	var evs []InsightEvent
	err := s.StreamFunnelSummary(ctx, []FunnelInsightInput{{JobTitle: "后端", Department: "研发", Headcount: 3, Filled: 1, New: 10, Hired: 1, ConversionRate: 10}}, "", func(e InsightEvent) { evs = append(evs, e) })
	return evs, err
}

func deltaText(evs []InsightEvent) string {
	var b strings.Builder
	for _, e := range evs {
		if e.Stage == "delta" {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func TestInsightAIPath(t *testing.T) {
	f := &fakeStreamer{configured: true, chunks: []string{"你好", "世界"}}
	evs, err := collect(t, newTestInsight(f), context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 || evs[0].Text != "你好" || evs[1].Text != "世界" {
		t.Fatalf("%+v", evs)
	}
	if last := evs[2]; last.Stage != "done" || last.UsedAI == nil || !*last.UsedAI {
		t.Errorf("done %+v", last)
	}
	if !strings.Contains(f.gotUser, "\"job_title\": \"后端\"") || !strings.Contains(f.gotUser, "\"total_headcount\": 3") {
		t.Errorf("prompt %q", f.gotUser)
	}
}

func TestInsightNotConfiguredFallback(t *testing.T) {
	evs, err := collect(t, newTestInsight(&fakeStreamer{}), context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if evs[0].Stage != "calling" {
		t.Errorf("first %+v", evs[0])
	}
	txt := deltaText(evs)
	if !strings.Contains(txt, "当前共有 1 个招聘岗位，编制 3 人，已入职 1 人，累计入库简历 10 份") || !strings.HasSuffix(txt, "加快offer发放节奏。") {
		t.Errorf("fallback %q", txt)
	}
	if last := evs[len(evs)-1]; last.Stage != "done" || last.UsedAI == nil || *last.UsedAI {
		t.Errorf("done %+v", last)
	}
}

func TestInsightErrorBeforeText(t *testing.T) {
	evs, err := collect(t, newTestInsight(&fakeStreamer{configured: true, err: errors.New("boom")}), context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if evs[0].Stage != "error" || !strings.Contains(evs[0].Text, "boom") {
		t.Errorf("first %+v", evs[0])
	}
	if !strings.Contains(deltaText(evs), "本地兜底摘要") || *evs[len(evs)-1].UsedAI {
		t.Errorf("no fallback: %+v", evs[len(evs)-1])
	}
}

func TestInsightEmptyResponseFallback(t *testing.T) {
	evs, _ := collect(t, newTestInsight(&fakeStreamer{configured: true}), context.Background())
	if evs[0].Stage != "error" || !strings.Contains(deltaText(evs), "本地兜底摘要") {
		t.Errorf("%+v", evs[0])
	}
}

func TestInsightErrorAfterText(t *testing.T) {
	evs, _ := collect(t, newTestInsight(&fakeStreamer{configured: true, chunks: []string{"部分"}, err: errors.New("x")}), context.Background())
	if deltaText(evs) != "部分" {
		t.Errorf("should not append fallback after partial text: %q", deltaText(evs))
	}
	if last := evs[len(evs)-1]; last.Stage != "done" || *last.UsedAI {
		t.Errorf("%+v", last)
	}
}

func TestInsightCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeStreamer{configured: true, chunks: []string{"a", "b", "c"}, onChunkHook: func(i int) {
		if i == 0 {
			cancel()
		}
	}}
	evs, err := collect(t, newTestInsight(f), ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	for _, e := range evs {
		if e.Stage == "done" {
			t.Error("done emitted after cancel")
		}
	}
	if deltaText(evs) != "a" {
		t.Errorf("deltas %q", deltaText(evs))
	}

	// cancelled during fallback typing
	ctx2, cancel2 := context.WithCancel(context.Background())
	n := 0
	err = newTestInsight(&fakeStreamer{}).StreamFunnelSummary(ctx2, nil, "", func(e InsightEvent) {
		if e.Stage == "delta" {
			if n++; n == 2 {
				cancel2()
			}
		}
	})
	if !errors.Is(err, context.Canceled) || n != 2 {
		t.Errorf("fallback cancel: %v n=%d", err, n)
	}
}

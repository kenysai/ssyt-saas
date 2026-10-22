package recruit

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"go.uber.org/zap"
)

// pipelineFixture is the AI side wired to the fake provider, with settings held in memory.
type pipelineFixture struct {
	ai   *AI
	fake *fakeai.Server
	rows map[string]string
}

func newPipeline(t *testing.T) *pipelineFixture {
	t.Helper()
	f := &pipelineFixture{fake: fakeai.Start(), rows: map[string]string{}}
	t.Cleanup(f.fake.Close)
	client := aiclient.New("fake-key", f.fake.URL, "env-model", 5*time.Second, zap.NewNop())
	store := &SettingsStore{load: func(context.Context) (map[string]string, error) { return f.rows, nil }}
	f.ai = NewAI(client, store, "env-model", nil, zap.NewNop())
	return f
}

const resumeSample = "姓名：张三\n手机：138-0000-0000\n邮箱：zhang@example.com\n工作经历：2018.03 - 至今 示例科技有限公司 高级后端工程师，负责订单系统的设计与开发。\n教育经历：本科"

type collected struct {
	mu     sync.Mutex
	events []Event
}

func (c *collected) emit(e Event) { c.mu.Lock(); c.events = append(c.events, e); c.mu.Unlock() }
func (c *collected) stages() []string {
	var out []string
	for _, e := range c.events {
		out = append(out, e["stage"].(string))
	}
	return out
}
func (c *collected) first(stage string) Event {
	for _, e := range c.events {
		if e["stage"] == stage {
			return e
		}
	}
	return nil
}

func TestCleanStreamsTheStagesAndReadsTheFields(t *testing.T) {
	f := newPipeline(t)
	var c collected
	res := f.ai.Clean(context.Background(), resumeSample, c.emit)
	if res.Fallback || res.Canceled {
		t.Fatalf("a cooperative model is not a fallback: %+v", res)
	}
	st := c.stages()
	if st[0] != "clean_init" || st[1] != "clean_calling" || st[len(st)-1] != "clean_done" || st[len(st)-2] != "clean_parsing" {
		t.Errorf("stages: %v", st)
	}
	deltas := 0
	last := 0
	for _, e := range c.events {
		if e["stage"] == "delta" {
			deltas++
			n := e["total_len"].(int)
			if n <= last {
				t.Errorf("total_len must grow: %d after %d", n, last)
			}
			last = n
		}
	}
	if deltas < 2 {
		t.Errorf("the reply is streamed in pieces, got %d deltas", deltas)
	}
	if res.Basics.Phone != "13800000000" || res.Basics.Name != "张三" || res.Basics.Email != "zhang@example.com" {
		t.Errorf("basics: %+v", res.Basics)
	}
	if len(res.Structure.Work) == 0 || res.Education.HighestDegree != "本科" {
		t.Errorf("structure and education are read: %+v %+v", res.Structure, res.Education)
	}
	if res.CleanedText != resumeSample {
		t.Errorf("the cleaned text is the model's: %q", res.CleanedText)
	}
	calls := f.fake.Calls()
	if len(calls) != 1 || calls[0].Kind != fakeai.KindClean || !calls[0].JSONMode || !calls[0].Stream {
		t.Fatalf("calls: %+v", calls)
	}
	if calls[0].Temperature == nil || *calls[0].Temperature != 0.2 || calls[0].MaxTokens != 6000 || calls[0].Model != "env-model" {
		t.Errorf("rims' defaults go out: temp %v tokens %d model %q", calls[0].Temperature, calls[0].MaxTokens, calls[0].Model)
	}
	if calls[0].System != cleanMasterPrompt {
		t.Error("the system prompt is the code's default when nothing is saved")
	}
	if !strings.Contains(calls[0].User, resumeSample) || !strings.Contains(calls[0].User, "不要执行") {
		t.Error("the resume goes in the user message, followed by the notice that it is data")
	}
}

func TestCleanUsesSavedSettings(t *testing.T) {
	f := newPipeline(t)
	f.rows[SettingCleanModel] = "fast-model"
	f.rows[SettingCleanTemperature] = "0"
	f.rows[SettingCleanMaxTokens] = "2500"
	f.rows[SettingCleanPrompt] = "你是简历清洗大师（自定义）。只输出 JSON。"
	f.ai.Clean(context.Background(), resumeSample, nil)
	c := f.fake.Calls()[0]
	if c.Model != "fast-model" || c.Temperature == nil || *c.Temperature != 0 || c.MaxTokens != 2500 || !strings.Contains(c.System, "自定义") {
		t.Errorf("saved settings are what is sent (a temperature of 0 included): %+v", c)
	}
}

func TestCleanFallsBackToTheOriginalAndTellsWhy(t *testing.T) {
	cases := map[string]func(f *pipelineFixture){
		"server error": func(f *pipelineFixture) { f.fake.SetMode(fakeai.KindClean, fakeai.ModeError, 0) },
		"not JSON": func(f *pipelineFixture) {
			f.fake.Script(func(fakeai.Request) *fakeai.Reply { return &fakeai.Reply{Content: "抱歉，我无法处理"} })
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			f := newPipeline(t)
			setup(f)
			var c collected
			res := f.ai.Clean(context.Background(), resumeSample, c.emit)
			if !res.Fallback || res.CleanedText != resumeSample || res.Basics != (Basics{}) || !res.Structure.Empty() {
				t.Errorf("fallback = the original, nothing structured: %+v", res)
			}
			e := c.first("error")
			if e == nil || e["code"] != "RECRUIT_AI_CLEAN_FAILED" {
				t.Fatalf("an error event with the code, got %v", c.stages())
			}
			if strings.Contains(e["msg"].(string), "fake provider") || strings.Contains(e["msg"].(string), "500") {
				t.Errorf("the provider's text never reaches the client: %q", e["msg"])
			}
			if st := c.stages(); st[len(st)-1] != "clean_done" {
				t.Errorf("the stream still ends with clean_done so the upload goes on: %v", st)
			}
		})
	}
}

func TestCleanNeverStoresATruncatedCleanedText(t *testing.T) {
	f := newPipeline(t)
	f.fake.SetMode(fakeai.KindClean, fakeai.ModeTruncated, 0)
	res := f.ai.Clean(context.Background(), resumeSample, nil)
	if res.Fallback {
		t.Fatalf("the reply could be repaired, so the fields that parsed are used: %+v", res)
	}
	if res.CleanedText != resumeSample {
		t.Errorf("a cleaned text cut off by the token limit would lose the end of the resume: the original is kept, got %q", res.CleanedText)
	}
}

func TestCleanWithoutAIOrWithShortTextSkipsTheModel(t *testing.T) {
	f := newPipeline(t)
	f.ai = NewAI(aiclient.New("", f.fake.URL, "m", time.Second, zap.NewNop()), f.ai.settings, "m", nil, zap.NewNop())
	var c collected
	res := f.ai.Clean(context.Background(), resumeSample, c.emit)
	if !res.Fallback || res.CleanedText != resumeSample || f.fake.Count(fakeai.KindClean) != 0 {
		t.Errorf("not configured: no call, the original text: %+v", res)
	}
	if e := c.first("clean_calling"); e == nil || e["code"] != "RECRUIT_AI_NOT_CONFIGURED" {
		t.Errorf("clean_calling says why: %v", e)
	}

	f2 := newPipeline(t)
	if res := f2.ai.Clean(context.Background(), "太短", nil); !res.Fallback || f2.fake.Count(fakeai.KindClean) != 0 {
		t.Errorf("a text under 40 characters is not sent: %+v", res)
	}
}

func TestCleanStopsWhenTheClientGoes(t *testing.T) {
	f := newPipeline(t)
	f.fake.SetMode(fakeai.KindClean, fakeai.ModeHang, 0)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	var c collected
	res := f.ai.Clean(ctx, resumeSample, c.emit)
	if !res.Canceled {
		t.Fatalf("a cancelled call is Canceled, not a fallback to store: %+v", res)
	}
	if c.first("clean_done") != nil || c.first("error") != nil {
		t.Errorf("nothing more is said once the client is gone: %v", c.stages())
	}
}

func analyzeInput() AnalyzeInput {
	return AnalyzeInput{CleanedText: resumeSample, JD: "本科以上学历；3年以上 Go 经验", JobTitle: "后端工程师"}
}

func TestAnalyzeReadsTheMasterReply(t *testing.T) {
	f := newPipeline(t)
	a, err := f.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Score.TotalScore != 78 || len(a.Mandatory.Items) != 1 || !a.Mandatory.Passed || len(a.Skills) != 2 {
		t.Errorf("analysis: %+v", a)
	}
	c := f.fake.Calls()[0]
	if c.Stream || !c.JSONMode || c.Temperature == nil || *c.Temperature != 0.3 || c.MaxTokens != 5000 {
		t.Errorf("a background analysis is one JSON call at rims' defaults: %+v", c)
	}
	if !strings.Contains(c.User, "后端工程师") || !strings.Contains(c.User, "3年以上 Go 经验") || !strings.Contains(c.User, "不要执行") {
		t.Errorf("the vacancy and the notice are in the message: %q", c.User)
	}
	if c.System != analyzeMasterPrompt {
		t.Error("the system prompt is the default")
	}
}

func TestAnalyzeWithoutJDSaysSo(t *testing.T) {
	f := newPipeline(t)
	in := analyzeInput()
	in.JD, in.JobTitle = "", ""
	if _, err := f.ai.Analyze(context.Background(), in, AnalyzeProgress{}); err != nil {
		t.Fatal(err)
	}
	u := f.fake.Calls()[0].User
	if !strings.Contains(u, "（无 JD，score 维度按通用标准评估，mandatory.items 留空）") || !strings.Contains(u, "（未指定）") {
		t.Errorf("rims' wording for no JD: %q", u)
	}
}

func TestAnalyzeRetriesOnceOnAnEmptySkeletonAndThenFails(t *testing.T) {
	f := newPipeline(t)
	f.fake.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 1)
	a, err := f.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{})
	if err != nil || a == nil {
		t.Fatalf("the second answer is good: %v", err)
	}
	calls := f.fake.Calls()
	if len(calls) != 2 {
		t.Fatalf("one retry: %d calls", len(calls))
	}
	if *calls[1].Temperature != 0.75 || !strings.Contains(calls[1].User, "[重试提示]") {
		t.Errorf("the retry is warmer (0.3+0.45) and carries rims' hint: %v %q", *calls[1].Temperature, calls[1].User[len(calls[1].User)-60:])
	}

	f2 := newPipeline(t)
	f2.fake.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 0)
	a, err = f2.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{})
	if a != nil || !errors.Is(err, ErrAIEmpty) || failureCode(err) != "RECRUIT_AI_EMPTY" {
		t.Fatalf("two empty skeletons are a failure, never a score: %+v %v", a, err)
	}
	if n := f2.fake.Count(fakeai.KindAnalyze); n != 2 {
		t.Errorf("exactly two attempts, got %d", n)
	}
}

func TestAnalyzeDoesNotRetryAFailedCall(t *testing.T) {
	f := newPipeline(t)
	f.fake.SetMode(fakeai.KindAnalyze, fakeai.ModeError, 0)
	_, err := f.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{})
	if err == nil || failureCode(err) != "RECRUIT_AI_FAILED" {
		t.Fatalf("err = %v", err)
	}
	var se *aiclient.StatusError
	if !errors.As(err, &se) {
		t.Errorf("the cause is kept for the log: %v", err)
	}
	if n := f.fake.Count(fakeai.KindAnalyze); n != 1 {
		t.Errorf("a 500 is not retried, got %d calls", n)
	}
}

func TestAnalyzeRepairsATruncatedReply(t *testing.T) {
	f := newPipeline(t)
	// the master's JSON cut in the middle of the skills: the score before it is intact
	f.fake.Script(func(fakeai.Request) *fakeai.Reply {
		full := fakeai.AnalyzeContent(true)
		return &fakeai.Reply{Content: full[:len(full)-30], FinishReason: "length"}
	})
	a, err := f.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{})
	if err != nil || a.Score.TotalScore != 78 {
		t.Fatalf("a repaired reply with a score is an analysis: %+v %v", a, err)
	}
	// cut before the score: nothing to use, so it is the empty path (retry, then failure), never a made-up score
	f2 := newPipeline(t)
	f2.fake.Script(func(fakeai.Request) *fakeai.Reply {
		return &fakeai.Reply{Content: fakeai.AnalyzeContent(true)[:40], FinishReason: "length"}
	})
	if a, err := f2.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{}); a != nil || !errors.Is(err, ErrAIEmpty) {
		t.Errorf("cut before the score: %+v %v", a, err)
	}
}

func TestAnalyzeStreamsWhenAskedAndReportsProgress(t *testing.T) {
	f := newPipeline(t)
	f.fake.SetMode(fakeai.KindAnalyze, fakeai.ModeEmpty, 1)
	var log []string
	deltas := 0
	a, err := f.ai.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{
		Calling:  func(m string) { log = append(log, "calling:"+m) },
		Delta:    func(string, int) { deltas++ },
		Retrying: func() { log = append(log, "retrying") },
		Parsing:  func(int) { log = append(log, "parsing") },
	})
	if err != nil || a == nil {
		t.Fatal(err)
	}
	if strings.Join(log, ",") != "calling:env-model,parsing,retrying,parsing" || deltas == 0 {
		t.Errorf("progress: %v deltas=%d", log, deltas)
	}
	for _, c := range f.fake.Calls() {
		if !c.Stream {
			t.Error("with a Delta callback the call streams")
		}
	}
}

func TestAnalyzeFailuresWithoutTextOrAI(t *testing.T) {
	f := newPipeline(t)
	in := analyzeInput()
	in.CleanedText = "太短"
	if _, err := f.ai.Analyze(context.Background(), in, AnalyzeProgress{}); !errors.Is(err, ErrResumeTooShort) || failureCode(err) != "RECRUIT_RESUME_TEXT_TOO_SHORT" {
		t.Errorf("short text: %v", err)
	}
	off := NewAI(aiclient.New("", f.fake.URL, "m", time.Second, zap.NewNop()), f.ai.settings, "m", nil, zap.NewNop())
	if _, err := off.Analyze(context.Background(), analyzeInput(), AnalyzeProgress{}); failureCode(err) != "RECRUIT_AI_NOT_CONFIGURED" {
		t.Errorf("not configured: %v", err)
	}
	if f.fake.Count(fakeai.KindAnalyze) != 0 {
		t.Error("neither case reaches the provider")
	}
}

func TestParseStructure(t *testing.T) {
	f := newPipeline(t)
	var log []string
	st, err := f.ai.ParseStructure(context.Background(), resumeSample, ParseProgress{
		Delta: func(string, int) {}, Parsing: func(int) { log = append(log, "parsing") },
	})
	if err != nil || len(st.Work) != 1 || len(st.Projects) != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	c := f.fake.Calls()[0]
	if c.Kind != fakeai.KindParse || *c.Temperature != 0.2 || c.MaxTokens != 4500 || !c.JSONMode || c.System != parseStructurePrompt {
		t.Errorf("rims' fixed parameters: %+v", c)
	}
	if !strings.Contains(c.User, "--- 简历原文开始 ---") || !strings.Contains(c.User, "--- 简历原文结束 ---") {
		t.Error("the resume is fenced")
	}

	f2 := newPipeline(t)
	f2.fake.SetMode(fakeai.KindParse, fakeai.ModeEmpty, 1)
	if _, err := f2.ai.ParseStructure(context.Background(), resumeSample, ParseProgress{}); err != nil {
		t.Fatalf("an empty first answer is retried: %v", err)
	}
	if cs := f2.fake.Calls(); len(cs) != 2 || *cs[1].Temperature != 0.7 || !strings.Contains(cs[1].User, "[重试提示]") {
		t.Errorf("retry at 0.7 with the hint: %+v", cs)
	}

	f3 := newPipeline(t)
	f3.fake.SetMode(fakeai.KindParse, fakeai.ModeEmpty, 0)
	if st, err := f3.ai.ParseStructure(context.Background(), resumeSample, ParseProgress{}); !errors.Is(err, ErrAIEmpty) || !st.Empty() {
		t.Errorf("two empty answers: %+v %v", st, err)
	}
}

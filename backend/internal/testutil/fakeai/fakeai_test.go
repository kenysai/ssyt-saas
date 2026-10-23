package fakeai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"go.uber.org/zap"
)

const (
	cleanSystem   = "你是简历清洗大师。输入是 PDF 自动提取的简历原文"
	analyzeSystem = "你是企业 HR 招聘分析大师。输入是已清洗的简历正文"
	parseSystem   = "你是一名专业的简历结构化解析专家。基于候选人简历原文"
	cleanUser     = "# 候选人简历原文（PDF 直接提取，可能含水印/重复/噪声）\n姓名：王小明\n手机：138-0000-0001\n邮箱：wang@example.com\n工作经历：某公司 后端\n\n请按系统要求输出 JSON：cleaned_resume_text"
)

func client(s *Server, timeout time.Duration) *aiclient.Client {
	return aiclient.New("fake-key", s.URL, "fake-model", timeout, zap.NewNop())
}

func decode(t *testing.T, content string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(content), &m); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, content)
	}
	return m
}

func TestDefaultRepliesPerStep(t *testing.T) {
	s := Start()
	defer s.Close()
	c := client(s, 5*time.Second)
	ctx := context.Background()

	res, err := c.Complete(ctx, "t", aiclient.CallOptions{JSONMode: true}, cleanSystem, cleanUser)
	if err != nil {
		t.Fatal(err)
	}
	clean := decode(t, res.Content)
	basics := clean["basics"].(map[string]any)
	if basics["phone"] != "13800000001" || basics["name"] != "王小明" || basics["email"] != "wang@example.com" {
		t.Errorf("basics = %v", basics)
	}
	if text := clean["cleaned_resume_text"].(string); !strings.Contains(text, "姓名：王小明") || strings.Contains(text, "请按系统要求") {
		t.Errorf("cleaned text = %q", text)
	}
	if len(clean["work_experience"].([]any)) == 0 || len(clean["project_experience"].([]any)) == 0 {
		t.Error("the default clean reply carries experience")
	}

	res, err = c.Complete(ctx, "t", aiclient.CallOptions{}, analyzeSystem, "# 目标职位\nX\n\n# 职位描述 JD\n本科以上\n\n# 候选人简历正文")
	if err != nil {
		t.Fatal(err)
	}
	an := decode(t, res.Content)
	if an["score"].(map[string]any)["total_score"].(float64) != 78 || len(an["mandatory"].(map[string]any)["items"].([]any)) != 1 || len(an["skills"].([]any)) != 2 {
		t.Errorf("analyze reply = %v", an)
	}
	res, _ = c.Complete(ctx, "t", aiclient.CallOptions{}, analyzeSystem, "# 职位描述 JD\n（无 JD，score 维度按通用标准评估，mandatory.items 留空）")
	if items := decode(t, res.Content)["mandatory"].(map[string]any)["items"].([]any); len(items) != 0 {
		t.Errorf("no JD, no mandatory items; got %v", items)
	}

	res, _ = c.Complete(ctx, "t", aiclient.CallOptions{}, parseSystem, "x")
	if p := decode(t, res.Content); len(p["work_experience"].([]any)) != 1 {
		t.Errorf("parse reply = %v", p)
	}

	res, _ = c.CompleteWithImages(ctx, "t", aiclient.CallOptions{}, "transcribe", "pages", []aiclient.Image{{MIME: "image/jpeg", Data: []byte{1}}, {MIME: "image/jpeg", Data: []byte{2}}})
	if res.Content != VisionText {
		t.Errorf("vision reply = %q", res.Content)
	}

	counts := map[Kind]int{}
	var images int
	for _, call := range s.Calls() {
		counts[call.Kind]++
		images += call.Images
	}
	if counts[KindClean] != 1 || counts[KindAnalyze] != 2 || counts[KindParse] != 1 || counts[KindVision] != 1 || images != 2 || s.Count(KindAnalyze) != 2 {
		t.Errorf("counts = %v images=%d", counts, images)
	}
}

func TestCallsRecordTheOptionsSent(t *testing.T) {
	s := Start()
	defer s.Close()
	_, err := client(s, 5*time.Second).Complete(context.Background(), "t",
		aiclient.CallOptions{Model: "m-x", Temperature: aiclient.Temp(0), MaxTokens: 123, JSONMode: true}, cleanSystem, cleanUser)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Calls()[0]
	if got.Model != "m-x" || got.Temperature == nil || *got.Temperature != 0 || got.MaxTokens != 123 || !got.JSONMode || got.Stream || got.System != cleanSystem {
		t.Errorf("recorded = %+v", got)
	}
}

func TestStreamingReply(t *testing.T) {
	s := Start()
	defer s.Close()
	var chunks int
	res, err := client(s, 5*time.Second).CompleteStream(context.Background(), "t", aiclient.CallOptions{}, parseSystem, "x", func(string) { chunks++ })
	if err != nil {
		t.Fatal(err)
	}
	if chunks < 3 || res.FinishReason != "stop" || res.Usage.TotalTokens == 0 {
		t.Errorf("chunks=%d res=%+v", chunks, res)
	}
	decode(t, res.Content)
	if !s.Calls()[0].Stream {
		t.Error("the call was not recorded as a stream")
	}
}

func TestModes(t *testing.T) {
	s := Start()
	defer s.Close()
	c := client(s, 700*time.Millisecond)
	ctx := context.Background()
	ask := func(k Kind) (aiclient.Result, error) {
		system := map[Kind]string{KindClean: cleanSystem, KindAnalyze: analyzeSystem, KindParse: parseSystem}[k]
		return c.Complete(ctx, "t", aiclient.CallOptions{}, system, cleanUser)
	}

	s.SetMode(KindAnalyze, ModeEmpty, 1)
	res, err := ask(KindAnalyze)
	if err != nil || decode(t, res.Content)["score"].(map[string]any)["total_score"].(float64) != 0 {
		t.Fatalf("empty skeleton: %v %v", res.Content, err)
	}
	if res, _ = ask(KindAnalyze); decode(t, res.Content)["score"].(map[string]any)["total_score"].(float64) != 78 {
		t.Error("the mode lasts for its number of requests only")
	}

	s.SetMode(KindClean, ModeTruncated, 0)
	res, err = ask(KindClean)
	if err != nil || !res.Truncated() || json.Valid([]byte(res.Content)) {
		t.Fatalf("truncated: finish=%q valid=%v err=%v", res.FinishReason, json.Valid([]byte(res.Content)), err)
	}
	if _, err = ask(KindParse); err != nil {
		t.Errorf("a mode of one step leaks into another: %v", err)
	}
	s.SetMode(KindClean, ModeOK, 0)

	s.SetMode(KindParse, ModeError, -1)
	var se *aiclient.StatusError
	if _, err = ask(KindParse); !errors.As(err, &se) || se.Status != 500 {
		t.Errorf("error mode: %v", err)
	}

	s.SetMode(KindParse, ModeHang, 1)
	if _, err = ask(KindParse); !errors.Is(err, aiclient.ErrTimeout) {
		t.Errorf("hang mode: err = %v, want ErrTimeout", err)
	}
}

// ModeSlow is the normal answer, late, for a number of requests: through the control route as the E2E specs use it.
func TestSlowModeDelaysTheNormalAnswerThroughTheControlRoute(t *testing.T) {
	s := Start()
	defer s.Close()
	c := client(s, 5*time.Second)
	body := `{"kind":"analyze","mode":"slow","times":1,"delay_ms":300}`
	res, err := http.Post(s.URL+"/__fake/mode", "application/json", strings.NewReader(body))
	if err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatalf("control route: %v %v", res, err)
	}
	start := time.Now()
	got, err := c.Complete(context.Background(), "t", aiclient.CallOptions{}, analyzeSystem, cleanUser)
	if err != nil || decode(t, got.Content)["score"].(map[string]any)["total_score"].(float64) != 78 {
		t.Fatalf("a slow answer is the normal one: %v %v", got.Content, err)
	}
	if d := time.Since(start); d < 250*time.Millisecond {
		t.Errorf("answered after %v, want the delay of 300ms", d)
	}
	start = time.Now()
	if _, err = c.Complete(context.Background(), "t", aiclient.CallOptions{}, analyzeSystem, cleanUser); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("the delay lasts for its number of requests only, the next took %v", d)
	}
}

func TestScriptWinsAndNilFallsThrough(t *testing.T) {
	s := Start()
	defer s.Close()
	s.Script(func(r Request) *Reply {
		if r.Kind == KindParse {
			return &Reply{Content: `{"work_experience":[],"project_experience":[]}`, FinishReason: "stop"}
		}
		if r.Kind == KindAnalyze {
			return &Reply{Status: 429}
		}
		return nil
	})
	c := client(s, 2*time.Second)
	ctx := context.Background()
	if res, _ := c.Complete(ctx, "t", aiclient.CallOptions{}, parseSystem, "x"); len(decode(t, res.Content)["work_experience"].([]any)) != 0 {
		t.Error("the script's reply was not used")
	}
	var se *aiclient.StatusError
	if _, err := c.Complete(ctx, "t", aiclient.CallOptions{}, analyzeSystem, "x"); !errors.As(err, &se) || !se.RateLimited() {
		t.Errorf("scripted 429: %v", err)
	}
	if res, _ := c.Complete(ctx, "t", aiclient.CallOptions{}, cleanSystem, cleanUser); decode(t, res.Content)["basics"].(map[string]any)["phone"] != "13800000001" {
		t.Error("a nil script result must fall back to the default")
	}
	s.Reset()
	if len(s.Calls()) != 0 {
		t.Error("Reset keeps no calls")
	}
	if res, _ := c.Complete(ctx, "t", aiclient.CallOptions{}, parseSystem, "x"); len(decode(t, res.Content)["work_experience"].([]any)) != 1 {
		t.Error("Reset must drop the script")
	}
}

func TestStreamCutOffAndSlowReplies(t *testing.T) {
	s := Start()
	defer s.Close()
	c := client(s, 3*time.Second)
	s.Script(func(r Request) *Reply {
		return &Reply{Content: strings.Repeat("字", 300), ChunkRunes: 10, CutAfter: 3}
	})
	res, err := c.CompleteStream(context.Background(), "t", aiclient.CallOptions{}, parseSystem, "x", nil)
	if err == nil || utf8Len(res.Content) != 30 {
		t.Errorf("a dropped stream: got %d runes, err = %v", utf8Len(res.Content), err)
	}

	s.Script(func(r Request) *Reply { return &Reply{Content: "ok", Delay: 150 * time.Millisecond} })
	start := time.Now()
	if _, err := c.Complete(context.Background(), "t", aiclient.CallOptions{}, parseSystem, "x"); err != nil || time.Since(start) < 140*time.Millisecond {
		t.Errorf("delay: %v after %v", err, time.Since(start))
	}
}

func utf8Len(s string) int { return len([]rune(s)) }

func TestControlRoutes(t *testing.T) {
	s := Start()
	defer s.Close()
	post := func(path, body string) int {
		resp, err := http.Post(s.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if post("/__fake/mode", `{"kind":"analyze","mode":"error","times":1}`) != 204 {
		t.Fatal("mode route")
	}
	var se *aiclient.StatusError
	if _, err := client(s, 2*time.Second).Complete(context.Background(), "t", aiclient.CallOptions{}, analyzeSystem, "x"); !errors.As(err, &se) {
		t.Fatalf("the mode set through the route was not applied: %v", err)
	}
	if post("/__fake/mode", `not json`) != 400 {
		t.Error("a bad body is refused")
	}

	resp, err := http.Get(s.URL + "/__fake/calls")
	if err != nil {
		t.Fatal(err)
	}
	var calls struct {
		Counts map[string]int `json:"counts"`
		Calls  []struct {
			Kind string `json:"kind"`
		} `json:"calls"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&calls)
	resp.Body.Close()
	if calls.Counts["analyze"] != 1 || len(calls.Calls) != 1 {
		t.Errorf("calls = %+v", calls)
	}
	if post("/__fake/reset", ``) != 204 || len(s.Calls()) != 0 {
		t.Error("reset route")
	}
}

func TestRequestsThatAreNotChatCompletionsAreRefused(t *testing.T) {
	s := Start()
	defer s.Close()
	resp, err := http.Post(s.URL+"/chat/completions", "application/json", bytes.NewReader([]byte("nope")))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || len(s.Calls()) != 0 {
		t.Errorf("status %d, calls %d", resp.StatusCode, len(s.Calls()))
	}
}

// GET /models lists the models, counts the asks and keeps the Authorization header; a status can be forced, and
// Reset puts the default list back.
func TestModelListCanBeScriptedAndIsCounted(t *testing.T) {
	s := Start()
	defer s.Close()
	c := client(s, 5*time.Second)
	got, err := c.ListModels(context.Background())
	if err != nil || len(got) != len(DefaultModels()) || got[3].ID != "gpt-image-1" || got[3].EndpointTypes[0] != "image-generation" {
		t.Fatalf("default list: %+v %v", got, err)
	}
	if s.ModelListCalls() != 1 || len(s.ModelListAuth()) != 1 || s.ModelListAuth()[0] != "Bearer fake-key" {
		t.Errorf("calls %d auth %v", s.ModelListCalls(), s.ModelListAuth())
	}

	s.SetModels(ModelEntry{ID: "only-one"})
	if got, _ = c.ListModels(context.Background()); len(got) != 1 || got[0].ID != "only-one" {
		t.Errorf("scripted list: %+v", got)
	}
	s.SetModelsStatus(500)
	var se *aiclient.StatusError
	if _, err = c.ListModels(context.Background()); !errors.As(err, &se) || se.Status != 500 {
		t.Errorf("forced status: %v", err)
	}
	// the control route does the same, for the E2E environment
	res, err := http.Post(s.URL+"/__fake/models", "application/json", strings.NewReader(`{"models":[{"id":"x-1"}],"status":0}`))
	if err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatalf("control route: %v %v", res, err)
	}
	if got, err = c.ListModels(context.Background()); err != nil || len(got) != 1 || got[0].ID != "x-1" {
		t.Errorf("after the control route: %+v %v", got, err)
	}
	s.Reset()
	if got, _ = c.ListModels(context.Background()); len(got) != len(DefaultModels()) || s.ModelListCalls() != 1 {
		t.Errorf("Reset: %d models, %d calls", len(got), s.ModelListCalls())
	}
}

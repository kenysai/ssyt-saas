// Package fakeai is a scriptable stand-in for an OpenAI-compatible chat completions API, for tests: the Go
// integration tests run it in process (testutil.Env.FakeAI) and the E2E environment runs it as a program
// (cmd/fakeai, started by scripts/test-backend.sh). No test may ever reach a real AI provider.
//
// By default it answers like a cooperative model: it recognises which step of the resume pipeline is asking
// (the cleaning master, the analysis master, the structure parser, or a vision transcription) from the system
// prompt, and returns a valid JSON reply for it, built from the resume text it was sent, so duplicate detection
// by phone number behaves like production. A test then breaks it on purpose: a scripted reply, or a mode per
// step (empty skeleton, truncated JSON, a 500, a hang). Streaming requests are answered as an SSE stream.
package fakeai

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Kind is the pipeline step a request belongs to.
type Kind string

const (
	KindClean   Kind = "clean"   // the cleaning master (system prompt "你是简历清洗大师")
	KindAnalyze Kind = "analyze" // the analysis master ("你是企业 HR 招聘分析大师")
	KindParse   Kind = "parse"   // the structure parser ("你是一名专业的简历结构化解析专家")
	KindVision  Kind = "vision"  // anything carrying images
	KindReport  Kind = "report"  // the recruitment report insight ("你是一位资深的招聘运营顾问")
	KindOther   Kind = "other"
)

// Request is what the fake saw of one call.
type Request struct {
	Kind        Kind
	Model       string
	System      string
	User        string
	Stream      bool
	JSONMode    bool
	Temperature *float64
	MaxTokens   int
	Images      int
}

// Mode changes how a step is answered; ModeOK is the default.
type Mode string

const (
	ModeOK        Mode = "ok"
	ModeEmpty     Mode = "empty"     // a valid reply with an empty skeleton (no score, no experience)
	ModeTruncated Mode = "truncated" // the JSON is cut off mid-way, finish_reason "length"
	ModeError     Mode = "error"     // HTTP 500
	ModeHang      Mode = "hang"      // never answers
	ModeSlow      Mode = "slow"      // the normal answer after a delay (SetDelay, "delay_ms" of the control route)
)

// Reply is a scripted answer.
type Reply struct {
	Status       int           // HTTP status; 0 = 200
	Content      string        // the assistant text
	FinishReason string        // default "stop"
	Delay        time.Duration // wait before answering
	Hang         bool          // never answer (until the client gives up)
	ChunkRunes   int           // runes per delta of a stream (default 24)
	CutAfter     int           // stream only: after this many deltas drop the connection without finishing
}

// Server is the fake.
type Server struct {
	// URL is the base URL for the client (AI_BASE_URL); set by Start.
	URL string

	mu     sync.Mutex
	calls  []Request
	script func(Request) *Reply
	modes  map[Kind]*modeState
	http   *httptest.Server

	// the model list (GET /models)
	models       []ModelEntry
	modelsStatus int
	modelsCalls  int
	modelsAuth   []string
}

// ModelEntry is one model of the fake's list; EndpointTypes is the gateway's "supported_endpoint_types".
type ModelEntry struct {
	ID            string   `json:"id"`
	EndpointTypes []string `json:"supported_endpoint_types,omitempty"`
}

// DefaultModels is what GET /models lists until a test says otherwise: chat models (the app's test AI_MODEL
// "fake-model" among them) and some that are not for chat.
func DefaultModels() []ModelEntry {
	return []ModelEntry{
		{ID: "fake-model", EndpointTypes: []string{"openai"}},
		{ID: "deepseek-v4-flash", EndpointTypes: []string{"openai", "openai-response"}},
		{ID: "claude-sonnet-5", EndpointTypes: []string{"anthropic", "openai"}},
		{ID: "gpt-image-1", EndpointTypes: []string{"image-generation", "openai"}},
		{ID: "wan2.6-i2v"},
		{ID: "text-embedding-3-small"},
	}
}

type modeState struct {
	mode  Mode
	times int // answers left in this mode; <0 = for ever
	delay time.Duration
}

// New returns a fake that is not listening; use Handler, or Start for an in-process server.
func New() *Server { return &Server{modes: map[Kind]*modeState{}, models: DefaultModels()} }

// Start listens on a free local port and sets URL.
func Start() *Server {
	s := New()
	s.http = httptest.NewServer(s.Handler())
	s.URL = s.http.URL
	return s
}

// Close stops a server made by Start.
func (s *Server) Close() {
	if s.http != nil {
		s.http.Close()
	}
}

// Script installs fn, asked first for every request: a nil result means "answer by default".
func (s *Server) Script(fn func(Request) *Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = fn
}

// SetMode answers the next times requests of kind k in mode m (times <= 0: for ever), then goes back to ModeOK.
func (s *Server) SetMode(k Kind, m Mode, times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m == ModeOK {
		delete(s.modes, k)
		return
	}
	s.modes[k] = &modeState{mode: m, times: times}
}

// SetDelay answers the next times requests of kind k like ModeOK does, but only after d: what an E2E spec needs to see
// a state that lasts (an analysis that is "running") on a fake that otherwise answers at once.
func (s *Server) SetDelay(k Kind, d time.Duration, times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modes[k] = &modeState{mode: ModeSlow, times: times, delay: d}
}

// Reset forgets the calls, the script and the modes.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls, s.script, s.modes = nil, nil, map[Kind]*modeState{}
	s.models, s.modelsStatus, s.modelsCalls, s.modelsAuth = DefaultModels(), 0, 0, nil
}

// SetModels replaces the list GET /models answers with.
func (s *Server) SetModels(entries ...ModelEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models = entries
}

// SetModelsStatus makes GET /models answer with that HTTP status (0 = the list again).
func (s *Server) SetModelsStatus(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modelsStatus = status
}

// ModelListCalls is how many times GET /models was asked, and ModelListAuth the Authorization header of each.
func (s *Server) ModelListCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modelsCalls
}

func (s *Server) ModelListAuth() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.modelsAuth...)
}

func (s *Server) listModels(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.modelsCalls++
	s.modelsAuth = append(s.modelsAuth, r.Header.Get("Authorization"))
	status, entries := s.modelsStatus, append([]ModelEntry(nil), s.models...)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if status != 0 && status != http.StatusOK {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":{"message":"fake gateway failure"}}`)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "success": true, "data": entries})
}

// Calls returns the requests seen so far, oldest first.
func (s *Server) Calls() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.calls...)
}

// Count is the number of requests of kind k seen so far.
func (s *Server) Count(k Kind) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.calls {
		if c.Kind == k {
			n++
		}
	}
	return n
}

// Handler serves /chat/completions and GET /models (also under /v1) and the control routes under /__fake/ that
// the E2E environment uses: POST mode {"kind","mode","times"}, POST models {"models","status"}, POST reset, GET calls.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", s.chat)
	mux.HandleFunc("/v1/chat/completions", s.chat)
	mux.HandleFunc("/models", s.listModels)
	mux.HandleFunc("/v1/models", s.listModels)
	mux.HandleFunc("/__fake/models", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Models []ModelEntry `json:"models"`
			Status int          `json:"status"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "POST {models, status}", http.StatusBadRequest)
			return
		}
		if in.Models != nil {
			s.SetModels(in.Models...)
		}
		s.SetModelsStatus(in.Status)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/mode", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind    Kind `json:"kind"`
			Mode    Mode `json:"mode"`
			Times   int  `json:"times"`
			DelayMS int  `json:"delay_ms"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "POST {kind, mode, times}", http.StatusBadRequest)
			return
		}
		if in.Mode == ModeSlow {
			s.SetDelay(in.Kind, time.Duration(in.DelayMS)*time.Millisecond, in.Times)
		} else {
			s.SetMode(in.Kind, in.Mode, in.Times)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/calls", func(w http.ResponseWriter, r *http.Request) {
		type call struct {
			Kind     Kind   `json:"kind"`
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			JSONMode bool   `json:"json_mode"`
			Images   int    `json:"images"`
			UserHead string `json:"user_head"`
		}
		out := struct {
			Counts map[Kind]int `json:"counts"`
			Calls  []call       `json:"calls"`
		}{Counts: map[Kind]int{}, Calls: []call{}}
		for _, c := range s.Calls() {
			out.Counts[c.Kind]++
			out.Calls = append(out.Calls, call{c.Kind, c.Model, c.Stream, c.JSONMode, c.Images, head(c.User, 120)})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

func head(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// wire shapes of the request
type wireMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type wireRequest struct {
	Model          string        `json:"model"`
	Messages       []wireMessage `json:"messages"`
	Temperature    *float64      `json:"temperature"`
	MaxTokens      int           `json:"max_tokens"`
	Stream         bool          `json:"stream"`
	ResponseFormat *struct {
		Type string `json:"type"`
	} `json:"response_format"`
}

func parseRequest(body []byte) (Request, error) {
	var w wireRequest
	if err := json.Unmarshal(body, &w); err != nil {
		return Request{}, err
	}
	req := Request{Model: w.Model, Stream: w.Stream, Temperature: w.Temperature, MaxTokens: w.MaxTokens,
		JSONMode: w.ResponseFormat != nil && w.ResponseFormat.Type == "json_object"}
	for _, m := range w.Messages {
		var text string
		if json.Unmarshal(m.Content, &text) != nil {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal(m.Content, &parts); err != nil {
				return Request{}, err
			}
			for _, p := range parts {
				if p.Type == "image_url" {
					req.Images++
				} else {
					text += p.Text
				}
			}
		}
		switch m.Role {
		case "system":
			req.System = text
		case "user":
			req.User = text
		}
	}
	switch {
	case req.Images > 0:
		req.Kind = KindVision
	case strings.Contains(req.System, "简历清洗大师"):
		req.Kind = KindClean
	case strings.Contains(req.System, "招聘分析大师"):
		req.Kind = KindAnalyze
	case strings.Contains(req.System, "简历结构化解析专家"):
		req.Kind = KindParse
	case strings.Contains(req.System, "招聘运营顾问"):
		req.Kind = KindReport
	default:
		req.Kind = KindOther
		if k, ok := examKindOf(req.System); ok {
			req.Kind = k
		}
	}
	return req, nil
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	req, err := parseRequest(body)
	if r.Method != http.MethodPost || err != nil {
		http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusBadRequest)
		return
	}
	reply := s.decide(req)

	if reply.Hang {
		<-r.Context().Done()
		return
	}
	if reply.Delay > 0 {
		select {
		case <-time.After(reply.Delay):
		case <-r.Context().Done():
			return
		}
	}
	if reply.Status != 0 && reply.Status != http.StatusOK {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.Status)
		_, _ = io.WriteString(w, `{"error":{"message":"fake provider failure"}}`)
		return
	}
	finish := reply.FinishReason
	if finish == "" {
		finish = "stop"
	}
	usage := fmt.Sprintf(`{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d}`,
		utf8.RuneCountInString(req.System+req.User)/2, utf8.RuneCountInString(reply.Content)/2,
		(utf8.RuneCountInString(req.System+req.User)+utf8.RuneCountInString(reply.Content))/2)

	if !req.Stream {
		w.Header().Set("Content-Type", "application/json")
		msg, _ := json.Marshal(map[string]any{"role": "assistant", "content": reply.Content})
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":%s,"finish_reason":%q}],"usage":%s}`, msg, finish, usage)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fl, _ := w.(http.Flusher)
	send := func(frame string) {
		_, _ = io.WriteString(w, "data: "+frame+"\n\n")
		if fl != nil {
			fl.Flush()
		}
	}
	size := reply.ChunkRunes
	if size <= 0 {
		size = 24
	}
	runes := []rune(reply.Content)
	sent := 0
	for i := 0; i < len(runes); i += size {
		if reply.CutAfter > 0 && sent >= reply.CutAfter {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		delta, _ := json.Marshal(string(runes[i:min(i+size, len(runes))]))
		send(fmt.Sprintf(`{"choices":[{"delta":{"content":%s}}]}`, delta))
		sent++
	}
	send(fmt.Sprintf(`{"choices":[{"delta":{},"finish_reason":%q}]}`, finish))
	send(fmt.Sprintf(`{"choices":[],"usage":%s}`, usage))
	send("[DONE]")
}

// decide records the request and picks the answer: the script, else the kind's mode, else the default.
func (s *Server) decide(req Request) Reply {
	s.mu.Lock()
	s.calls = append(s.calls, req)
	script := s.script
	mode := ModeOK
	var delay time.Duration
	if st := s.modes[req.Kind]; st != nil {
		mode, delay = st.mode, st.delay
		if st.times > 0 {
			if st.times--; st.times == 0 {
				delete(s.modes, req.Kind)
			}
		}
	}
	s.mu.Unlock()

	if script != nil {
		if r := script(req); r != nil {
			return *r
		}
	}
	switch mode {
	case ModeSlow:
		return Reply{Content: DefaultContent(req), Delay: delay}
	case ModeError:
		return Reply{Status: http.StatusInternalServerError}
	case ModeHang:
		return Reply{Hang: true}
	case ModeEmpty:
		return Reply{Content: EmptySkeleton(req.Kind)}
	case ModeTruncated:
		return Reply{Content: TruncateJSON(DefaultContent(req)), FinishReason: "length"}
	}
	return Reply{Content: DefaultContent(req)}
}

// DefaultContent is what a cooperative model answers to req.
func DefaultContent(req Request) string {
	switch req.Kind {
	case KindClean:
		return CleanContent(resumeTextOf(req.User))
	case KindAnalyze:
		return AnalyzeContent(!strings.Contains(req.User, "（无 JD"))
	case KindParse:
		return ParseContent()
	case KindVision:
		return VisionText
	case KindReport:
		return ReportInsightText
	case KindExamGenerate:
		return ExamGenerateContent(req)
	case KindExamGrade:
		return ExamGradeContent(req)
	}
	return "ok"
}

// VisionText is the transcription the fake returns for pictures: a resume with a fixed, made-up phone number.
const VisionText = "姓名：图像识别候选人\n手机：13700000099\n邮箱：vision.sample@example.com\n求职意向：测试工程师\n工作经历：2018.03 - 至今 示例软件有限公司 测试工程师，负责自动化测试平台的建设。\n教育经历：2010.09 - 2014.06 示例大学 软件工程 本科\n专业技能：熟悉 Python、Selenium、JMeter。"

// ReportInsightText is what the fake answers a report insight: a summary with the numbered suggestions the prompt asks
// for, and no number of its own.
const ReportInsightText = "本期招聘整体平稳，漏斗各环节的转化没有明显异常，但仍有可以改进的地方。1. 优化简历筛选标准。2. 关注高分候选人尽快约面。3. 复盘淘汰原因。"

var (
	resumeBlockRe = regexp.MustCompile(`(?s)候选人简历原文[^\n]*\n(.*?)\n\n请按系统要求`)
	nameRe        = regexp.MustCompile(`姓名[：:]\s*([^\s,，;；]{2,8})`)
	emailRe       = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	mobileRe      = regexp.MustCompile(`(?:^|[^0-9])(1[3-9][0-9]{9})(?:[^0-9]|$)`)
	digitSepRe    = regexp.MustCompile(`([0-9])[\s\-]([0-9])`)
)

func resumeTextOf(user string) string {
	if m := resumeBlockRe.FindStringSubmatch(user); m != nil {
		return m[1]
	}
	return user
}

// CleanContent is a cleaning master reply for the given raw text: the text itself as the cleaned text, and
// name, phone and e-mail found in it by the simplest means.
func CleanContent(raw string) string {
	compact := raw
	for i := 0; i < 3; i++ { // 138-0000-0000, 138 0000 0000
		compact = digitSepRe.ReplaceAllString(compact, "$1$2")
	}
	basics := map[string]any{"name": "测试候选人", "phone": "", "email": "", "base_city": "上海", "years_of_experience": 5,
		"age": 30, "expected_salary": "", "source": ""}
	if m := nameRe.FindStringSubmatch(raw); m != nil {
		basics["name"] = m[1]
	}
	if m := mobileRe.FindStringSubmatch(compact); m != nil {
		basics["phone"] = m[1]
	}
	if m := emailRe.FindString(raw); m != "" {
		basics["email"] = m
	}
	out := map[string]any{
		"cleaned_resume_text": raw,
		"basics":              basics,
		"education": map[string]any{"highest_degree": "本科", "fulltime_degree": "本科", "bachelor_path": "统招",
			"history": []any{map[string]any{"school": "示例大学", "major": "计算机科学与技术", "degree": "本科", "period": "2010.09 - 2014.06", "type": "全日制统招"}},
			"raw":     "示例大学 计算机科学与技术 本科 2010.09 - 2014.06"},
		"work_experience":    workExperience(),
		"project_experience": projectExperience(),
	}
	return mustJSON(out)
}

func workExperience() []any {
	return []any{map[string]any{"company": "示例科技有限公司", "period": "2018.03 - 至今", "title": "高级后端工程师", "duties": "负责订单系统的设计与开发\n主导微服务拆分"}}
}

func projectExperience() []any {
	return []any{map[string]any{"name": "智能风控平台", "period": "2021.05 - 2022.10", "description": "面向互联网金融的实时风控平台",
		"responsibilities": "设计规则引擎，实现毫秒级决策", "tech_stack": []any{"Go", "Redis", "ClickHouse"}}}
}

// AnalyzeContent is an analysis master reply: a score of 78, and, when withJD, one met mandatory condition.
func AnalyzeContent(withJD bool) string {
	mandatory := map[string]any{"passed": true, "items": []any{}, "summary": ""}
	if withJD {
		mandatory = map[string]any{"passed": true, "summary": "全部必备条件已满足，建议进入面试",
			"items": []any{map[string]any{"requirement": "本科以上学历", "met": true, "evidence": "本科·示例大学，全日制统招"}}}
	}
	return mustJSON(map[string]any{
		"mandatory": mandatory,
		"score": map[string]any{
			"total_score":           78,
			"dimensions":            map[string]any{"tech_match": 80, "background_match": 75, "stability_match": 78},
			"core_advantages":       []any{"五年以上后端开发经验", "有微服务拆分与重构经验", "做过高并发交易系统"},
			"risk_warnings":         []any{"缺少带团队的完整描述"},
			"interview_suggestions": "1. 编码题方向：并发与缓存\n2. 项目深挖方向：风控规则引擎\n3. 系统设计方向：订单系统",
		},
		"skills": []any{map[string]any{"skill": "Go", "level": "熟悉"}, map[string]any{"skill": "SQL", "level": "掌握"}},
	})
}

// ParseContent is a structure parser reply.
func ParseContent() string {
	return mustJSON(map[string]any{"work_experience": workExperience(), "project_experience": projectExperience()})
}

// EmptySkeleton is the valid-but-empty reply a model gives when it did not really read the resume.
func EmptySkeleton(k Kind) string {
	switch k {
	case KindClean:
		return mustJSON(map[string]any{"cleaned_resume_text": "", "basics": map[string]any{}, "education": map[string]any{},
			"work_experience": []any{}, "project_experience": []any{}})
	case KindAnalyze:
		return mustJSON(map[string]any{
			"mandatory": map[string]any{"passed": true, "items": []any{}, "summary": ""},
			"score": map[string]any{"total_score": 0, "dimensions": map[string]any{"tech_match": 0, "background_match": 0, "stability_match": 0},
				"core_advantages": []any{}, "risk_warnings": []any{}, "interview_suggestions": ""},
			"skills": []any{}})
	case KindParse:
		return mustJSON(map[string]any{"work_experience": []any{}, "project_experience": []any{}})
	case KindExamGenerate, KindExamGrade:
		return examEmptySkeleton(k)
	}
	return ""
}

// TruncateJSON cuts a JSON text off in the middle of a value, as a reply that hit max_tokens looks.
func TruncateJSON(s string) string {
	runes := []rune(s)
	return string(runes[:len(runes)*3/5])
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Package faketypesafe is a scriptable stand-in for the TypeSafe System One API (POST /v1/systemone), for tests:
// the Go integration tests run it in process (testutil.Env.FakeTS) and the E2E environment runs it as a program
// (cmd/faketypesafe, started by scripts/test-backend.sh on TEST_FAKE_TS_PORT). No test may ever reach the real
// TypeSafe service.
//
// By default it answers like a cooperative model with a fixed, deterministic opinion (see defaultAnswer). A test
// then scripts it: a reply per request (Script), a failure mode for the next n requests (SetMode: 429, 529, 500,
// slow, hang, a missing answer, a wrong-typed answer, a body that is not JSON, low confidence), or a fixed answer
// per question id (SetAnswer). It validates the request like the real API (422 for a malformed question, 401
// without a bearer key) and records what it received, in order, so a test can assert what was sent (the state
// of a request must hold no phone number, the options of a Choice keep their order, ...).
package faketypesafe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Question is one question of a recorded request, in the order the client sent it.
type Question struct {
	ID           string
	Type         string   // noul | choice | score
	Instructions string   // the instructions as JSON text (a string is shown with its quotes)
	Options      []string // choice: the option names in the order sent
	Levels       int      // score: the number of levels
}

// Request is what the fake saw of one call.
type Request struct {
	Model         string
	Authorization string
	StateJSON     string // the state exactly as sent (JSON text)
	Questions     []Question
	Body          string // the whole body, for byte-level assertions
}

// State returns the state as a string when it was one, else its JSON text.
func (r Request) State() string {
	var s string
	if json.Unmarshal([]byte(r.StateJSON), &s) == nil {
		return s
	}
	return r.StateJSON
}

// Answer is one answer of a Reply, in the wire shape of the real API.
type Answer struct {
	Type          string             `json:"type"`
	Noul          *float64           `json:"noul,omitempty"`
	Choice        string             `json:"choice,omitempty"`
	Score         *float64           `json:"score,omitempty"`
	Confidence    *float64           `json:"confidence,omitempty"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
	Legend        map[string]any     `json:"legend,omitempty"`
}

// NoulAnswer is a Noul answer with probability p of yes.
func NoulAnswer(p float64) Answer { return Answer{Type: "noul", Noul: &p} }

// ChoiceAnswer picks name, with the given probabilities (by option) and confidence.
func ChoiceAnswer(name string, probs map[string]float64, confidence float64) Answer {
	return Answer{Type: "choice", Choice: name, Probabilities: probs, Confidence: &confidence}
}

// ScoreAnswer scores score, with probabilities by level number and confidence.
func ScoreAnswer(score float64, probs map[string]float64, confidence float64) Answer {
	return Answer{Type: "score", Score: &score, Probabilities: probs, Confidence: &confidence}
}

// Reply is a scripted answer to one request.
type Reply struct {
	Status  int               // HTTP status; 0 = 200
	Headers map[string]string // e.g. Retry-After
	Delay   time.Duration     // wait before answering
	Hang    bool              // never answer (until the client gives up)
	Raw     string            // when set, this is the body verbatim (a 200 that is not valid JSON, an error body)
	Model   string            // "model" of a 200; default "fake-jev-1.0.0"
	Answers map[string]Answer // by question id; ids not listed get the default answer
	Drop    []string          // ids of questions to leave out of a 200 (a missing answer)
	Usage   *[2]int           // input/output tokens; default is derived from the body size
}

// Mode changes how requests are answered; ModeOK is the default.
type Mode string

const (
	ModeOK           Mode = "ok"
	ModeLowConf      Mode = "low_confidence" // every answer spread evenly: confidence ~0, noul 0.5
	ModeError        Mode = "error"          // HTTP 500
	ModeRateLimit    Mode = "rate_limit"     // HTTP 429 with Retry-After: 0
	ModeOverloaded   Mode = "overloaded"     // HTTP 529
	ModeHang         Mode = "hang"           // never answers
	ModeSlow         Mode = "slow"           // the normal answer after a delay (SetDelay, "delay_ms")
	ModeMissing      Mode = "missing_answer" // 200 without the last question's answer
	ModeWrongType    Mode = "wrong_type"     // 200 where the first answer has another type than its question
	ModeNotJSON      Mode = "not_json"       // 200 with a body that is not JSON
	ModeTooLarge     Mode = "too_large"      // 400 max_tokens_exceeded
	ModeUnauthorized Mode = "unauthorized"   // 401
)

// Server is the fake.
type Server struct {
	// URL is the server root; BaseURL() is what TYPESAFE_BASE_URL takes. Set by Start.
	URL string
	// Key, when not empty, is the only bearer key accepted (401 otherwise). Empty accepts any non-empty key.
	Key string

	mu      sync.Mutex
	calls   []Request
	script  func(Request) *Reply
	mode    Mode
	times   int // answers left in the mode; <0 = for ever
	delay   time.Duration
	answers map[string]Answer
	http    *httptest.Server
}

// New returns a fake that is not listening; use Handler, or Start for an in-process server.
func New() *Server { return &Server{mode: ModeOK, answers: map[string]Answer{}} }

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

// BaseURL is the value for TYPESAFE_BASE_URL (the API root including /v1).
func (s *Server) BaseURL() string { return s.URL + "/v1" }

// Script installs fn, asked first for every request: a nil result means "answer by default (or by mode)".
func (s *Server) Script(fn func(Request) *Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = fn
}

// SetMode answers the next times requests in mode m (times <= 0: for ever), then goes back to ModeOK.
func (s *Server) SetMode(m Mode, times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m == ModeOK {
		s.mode, s.times = ModeOK, 0
		return
	}
	if times <= 0 {
		times = -1
	}
	s.mode, s.times = m, times
}

// SetDelay answers the next times requests normally, but only after d.
func (s *Server) SetDelay(d time.Duration, times int) {
	s.SetMode(ModeSlow, times)
	s.mu.Lock()
	s.delay = d
	s.mu.Unlock()
}

// SetAnswer fixes the answer to the question with id, for every later request until Reset.
func (s *Server) SetAnswer(id string, a Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[id] = a
}

// Reset forgets the calls, the script, the mode and the fixed answers.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls, s.script, s.mode, s.times, s.delay, s.answers = nil, nil, ModeOK, 0, 0, map[string]Answer{}
}

// Calls returns the requests seen so far, oldest first (also the ones answered with an error).
func (s *Server) Calls() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.calls...)
}

// Count is the number of requests seen so far.
func (s *Server) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

// Handler serves POST /v1/systemone (also /systemone) and the control routes under /__fake/ the E2E
// environment uses: POST mode {"mode","times","delay_ms"}, POST answer {"id","answer"}, POST reset, GET calls.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/systemone", s.systemOne)
	mux.HandleFunc("/systemone", s.systemOne)
	mux.HandleFunc("/__fake/mode", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Mode    Mode `json:"mode"`
			Times   int  `json:"times"`
			DelayMS int  `json:"delay_ms"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "POST {mode, times, delay_ms}", http.StatusBadRequest)
			return
		}
		if in.Mode == ModeSlow {
			s.SetDelay(time.Duration(in.DelayMS)*time.Millisecond, in.Times)
		} else {
			s.SetMode(in.Mode, in.Times)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/answer", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     string `json:"id"`
			Answer Answer `json:"answer"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&in) != nil || in.ID == "" {
			http.Error(w, "POST {id, answer}", http.StatusBadRequest)
			return
		}
		s.SetAnswer(in.ID, in.Answer)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/reset", func(w http.ResponseWriter, r *http.Request) {
		s.Reset()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/__fake/calls", func(w http.ResponseWriter, r *http.Request) {
		type call struct {
			Model     string     `json:"model"`
			State     string     `json:"state"`
			Questions []Question `json:"questions"`
		}
		out := struct {
			Count int    `json:"count"`
			Calls []call `json:"calls"`
		}{Calls: []call{}}
		for _, c := range s.Calls() {
			out.Count++
			out.Calls = append(out.Calls, call{c.Model, c.StateJSON, c.Questions})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	return mux
}

type wireQuestion struct {
	Type         string          `json:"type"`
	Instructions json.RawMessage `json:"instructions"`
	Criteria     json.RawMessage `json:"criteria"`
}

// parse reads the body the way the real API validates it; the error text is a 422 detail path.
func parse(body []byte) (Request, error) {
	var w struct {
		Model     string          `json:"model"`
		State     json.RawMessage `json:"state"`
		Questions json.RawMessage `json:"questions"`
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return Request{}, fmt.Errorf("body")
	}
	if w.Model == "" {
		return Request{}, fmt.Errorf("body.model")
	}
	if len(w.State) == 0 || string(w.State) == "null" {
		return Request{}, fmt.Errorf("body.state")
	}
	req := Request{Model: w.Model, StateJSON: string(w.State), Body: string(body)}
	// questions is an object: walk it with a decoder to keep the key order
	dec := json.NewDecoder(bytes.NewReader(w.Questions))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return Request{}, fmt.Errorf("body.questions")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return Request{}, fmt.Errorf("body.questions")
		}
		id := kt.(string)
		var q wireQuestion
		if err := dec.Decode(&q); err != nil {
			return Request{}, fmt.Errorf("body.questions.%s", id)
		}
		fq := Question{ID: id, Type: q.Type, Instructions: string(q.Instructions)}
		switch q.Type {
		case "noul":
		case "choice":
			names, err := objectKeys(q.Criteria)
			if err != nil || len(names) < 1 || len(names) > 255 {
				return Request{}, fmt.Errorf("body.questions.%s.criteria", id)
			}
			fq.Options = names
		case "score":
			var levels []json.RawMessage
			if err := json.Unmarshal(q.Criteria, &levels); err != nil || len(levels) < 1 || len(levels) > 10 {
				return Request{}, fmt.Errorf("body.questions.%s.criteria", id)
			}
			fq.Levels = len(levels)
		default:
			return Request{}, fmt.Errorf("body.questions.%s.type", id)
		}
		req.Questions = append(req.Questions, fq)
	}
	if len(req.Questions) == 0 {
		return Request{}, fmt.Errorf("body.questions")
	}
	return req, nil
}

func objectKeys(raw json.RawMessage) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("not an object")
	}
	var keys []string
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		keys = append(keys, kt.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

func (s *Server) systemOne(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	auth := r.Header.Get("Authorization")
	key := strings.TrimPrefix(auth, "Bearer ")
	req, perr := parse(body)
	if perr != nil {
		// record what could be read: a malformed request is still a call the test may want to see
		req = Request{Body: string(body)}
	}
	req.Authorization = auth

	s.mu.Lock()
	s.calls = append(s.calls, req)
	script := s.script
	mode, delay := s.mode, s.delay
	if s.mode != ModeOK && s.times > 0 {
		if s.times--; s.times == 0 {
			s.mode, s.delay = ModeOK, 0
		}
	}
	fixed := make(map[string]Answer, len(s.answers))
	for k, v := range s.answers {
		fixed[k] = v
	}
	s.mu.Unlock()

	if !strings.HasPrefix(auth, "Bearer ") || key == "" || (s.Key != "" && key != s.Key) {
		writeJSON(w, http.StatusUnauthorized, `{"detail":"invalid api key"}`)
		return
	}
	if perr != nil {
		writeJSON(w, http.StatusUnprocessableEntity, fmt.Sprintf(`{"detail":[{"loc":%s,"msg":"invalid","type":"value_error","input":"(redacted by the fake)"}]}`, locJSON(perr.Error())))
		return
	}

	reply := s.decide(req, script, mode, delay, fixed)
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
	for k, v := range reply.Headers {
		w.Header().Set(k, v)
	}
	if reply.Raw != "" {
		st := reply.Status
		if st == 0 {
			st = http.StatusOK
		}
		writeJSON(w, st, reply.Raw)
		return
	}
	if reply.Status != 0 && reply.Status != http.StatusOK {
		writeJSON(w, reply.Status, `{"detail":"fake failure"}`)
		return
	}
	model := reply.Model
	if model == "" {
		model = "fake-jev-1.0.0"
	}
	answers := map[string]Answer{}
	drop := map[string]bool{}
	for _, id := range reply.Drop {
		drop[id] = true
	}
	for _, q := range req.Questions {
		if drop[q.ID] {
			continue
		}
		if a, ok := reply.Answers[q.ID]; ok {
			answers[q.ID] = a
		} else {
			answers[q.ID] = defaultAnswer(q)
		}
	}
	in, out := len(body)/3, 4*len(req.Questions)
	if reply.Usage != nil {
		in, out = reply.Usage[0], reply.Usage[1]
	}
	b, _ := json.Marshal(map[string]any{"model": model, "answers": answers, "usage": map[string]int{"input_tokens": in, "output_tokens": out}})
	writeJSON(w, http.StatusOK, string(b))
}

func locJSON(path string) string {
	parts := strings.Split(path, ".")
	b, _ := json.Marshal(parts)
	return string(b)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// decide picks the reply: the script, else the mode, else the default (with the fixed answers).
func (s *Server) decide(req Request, script func(Request) *Reply, mode Mode, delay time.Duration, fixed map[string]Answer) Reply {
	if script != nil {
		if r := script(req); r != nil {
			return *r
		}
	}
	base := Reply{Answers: fixed}
	switch mode {
	case ModeSlow:
		base.Delay = delay
	case ModeError:
		return Reply{Status: http.StatusInternalServerError}
	case ModeRateLimit:
		return Reply{Status: http.StatusTooManyRequests, Headers: map[string]string{"Retry-After": "0"}}
	case ModeOverloaded:
		return Reply{Status: 529}
	case ModeHang:
		return Reply{Hang: true}
	case ModeUnauthorized:
		return Reply{Status: http.StatusUnauthorized}
	case ModeTooLarge:
		return Reply{Status: http.StatusBadRequest, Raw: `{"detail":"max_tokens_exceeded"}`}
	case ModeNotJSON:
		return Reply{Raw: "<html>gateway says hello</html>"}
	case ModeMissing:
		if n := len(req.Questions); n > 0 {
			base.Drop = []string{req.Questions[n-1].ID}
		}
	case ModeWrongType:
		if len(req.Questions) > 0 {
			q := req.Questions[0]
			wrong := "noul"
			if q.Type == "noul" {
				wrong = "score"
			}
			p := 0.5
			base.Answers = map[string]Answer{q.ID: {Type: wrong, Noul: &p}}
			for k, v := range fixed {
				if k != q.ID {
					base.Answers[k] = v
				}
			}
		}
	case ModeLowConf:
		answers := map[string]Answer{}
		for _, q := range req.Questions {
			answers[q.ID] = uniformAnswer(q)
		}
		base.Answers = answers
	}
	return base
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }

// defaultAnswer is the fake's standing opinion, deterministic so a test can rely on it:
//   - Noul: 0.9 (yes), no confidence in the wire answer, like the real API;
//   - Choice: the first option, probability 0.8, the rest sharing 0.2; confidence 0.7;
//   - Score: the highest level, probability 0.8, the rest sharing 0.2 (so score is a little under the top); confidence 0.7.
func defaultAnswer(q Question) Answer {
	switch q.Type {
	case "noul":
		return NoulAnswer(0.9)
	case "choice":
		probs := map[string]float64{}
		for i, name := range q.Options {
			if i == 0 {
				probs[name] = 0.8
			} else {
				probs[name] = round(0.2 / float64(len(q.Options)-1))
			}
		}
		if len(q.Options) == 1 {
			probs[q.Options[0]] = 1
		}
		return ChoiceAnswer(q.Options[0], probs, 0.7)
	default:
		n := q.Levels
		top := n - 1
		probs := map[string]float64{}
		score := 0.0
		for i := 0; i < n; i++ {
			p := 0.0
			switch {
			case n == 1:
				p = 1
			case i == top:
				p = 0.8
			default:
				p = 0.2 / float64(n-1)
			}
			probs[strconv.Itoa(i)] = round(p)
			score += float64(i) * p
		}
		return ScoreAnswer(round(score), probs, 0.7)
	}
}

// uniformAnswer is an answer with all probability spread evenly: the model "does not know".
func uniformAnswer(q Question) Answer {
	switch q.Type {
	case "noul":
		return NoulAnswer(0.5)
	case "choice":
		probs := map[string]float64{}
		for _, name := range q.Options {
			probs[name] = round(1 / float64(len(q.Options)))
		}
		return ChoiceAnswer(q.Options[0], probs, 0)
	default:
		probs := map[string]float64{}
		for i := 0; i < q.Levels; i++ {
			probs[strconv.Itoa(i)] = round(1 / float64(q.Levels))
		}
		return ScoreAnswer(float64(q.Levels-1)/2, probs, 0)
	}
}

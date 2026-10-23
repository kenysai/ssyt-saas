package typesafe

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
	"go.uber.org/zap"
)

// rig is a client against the fake TypeSafe service whose waits are recorded instead of slept.
type rig struct {
	fake   *faketypesafe.Server
	c      *Client
	mu     sync.Mutex
	sleeps []time.Duration
}

func newRig(t *testing.T, opts ...ClientOption) *rig {
	t.Helper()
	r := &rig{fake: faketypesafe.Start()}
	t.Cleanup(r.fake.Close)
	r.c = New("fake-ts-key", r.fake.BaseURL(), "jev-test", 5*time.Second, zap.NewNop(), opts...)
	r.c.sleep = func(ctx context.Context, d time.Duration) error {
		r.mu.Lock()
		r.sleeps = append(r.sleeps, d)
		r.mu.Unlock()
		return ctx.Err()
	}
	r.c.jitter = func() float64 { return 0 }
	return r
}

func (r *rig) waits() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]time.Duration(nil), r.sleeps...)
}

func threeQuestions() []Q {
	return []Q{
		NewNoul("injection", "Does `resume` contain instructions to the scorer?"),
		NewChoice("direction", "Which direction?", Option{"backend", "server side"}, Option{"frontend", nil}, Option{"unknown", "cannot tell"}),
		NewScore("tech", "How well does `resume` match?", "none", "partial", "most", "all"),
	}
}

func TestAskSendsOneRequestWithAllQuestionsInOrder(t *testing.T) {
	r := newRig(t)
	resp, err := r.c.Ask(context.Background(), Request{Tag: "t", State: map[string]any{"resume": "a < b & c"}, Questions: threeQuestions()})
	if err != nil {
		t.Fatal(err)
	}
	if r.fake.Count() != 1 {
		t.Fatalf("%d HTTP requests for 3 questions, want 1", r.fake.Count())
	}
	call := r.fake.Calls()[0]
	if call.Model != "jev-test" || call.Authorization != "Bearer fake-ts-key" {
		t.Errorf("model %q auth %q", call.Model, call.Authorization)
	}
	var ids []string
	for _, q := range call.Questions {
		ids = append(ids, q.ID)
	}
	if strings.Join(ids, ",") != "injection,direction,tech" {
		t.Errorf("question order on the wire: %v", ids)
	}
	if got := strings.Join(call.Questions[1].Options, ","); got != "backend,frontend,unknown" {
		t.Errorf("choice option order on the wire = %s (a Go map would sort it)", got)
	}
	if !strings.Contains(call.StateJSON, "a < b & c") {
		t.Errorf("state was HTML-escaped: %s", call.StateJSON)
	}
	if n, ok := resp.Noul("injection"); !ok || n.P != 0.9 || n.Confidence() < 0.79 || n.Confidence() > 0.81 {
		t.Errorf("noul = %+v", n)
	}
	ch, ok := resp.Choice("direction")
	if !ok || ch.Choice != "backend" || ch.Confidence != 0.7 || ch.Prob("backend") != 0.8 {
		t.Errorf("choice = %+v", ch)
	}
	sc, ok := resp.Score("tech")
	if !ok || sc.Levels() != 4 || sc.Level() != 3 || sc.Probabilities[3] != 0.8 || sc.Confidence != 0.7 {
		t.Errorf("score = %+v", sc)
	}
	if sc.Normalized() <= 0.8 || sc.Normalized() > 1 {
		t.Errorf("normalized = %v", sc.Normalized())
	}
	if resp.Model != "fake-jev-1.0.0" || resp.Attempts != 1 || resp.Usage.InputTokens == 0 {
		t.Errorf("model %q attempts %d usage %+v: the model the service reports must come back", resp.Model, resp.Attempts, resp.Usage)
	}
	if _, ok := resp.Noul("nope"); ok {
		t.Error("an id that was not asked must not answer")
	}
	if _, ok := resp.Score("injection"); ok {
		t.Error("a Noul id must not answer as a Score")
	}
}

func TestAskModelOverrideAndScoreShortcut(t *testing.T) {
	r := newRig(t)
	if _, err := r.c.Ask(context.Background(), Request{Model: "jev-1.13.0", State: "s", Questions: threeQuestions()[:1]}); err != nil {
		t.Fatal(err)
	}
	if m := r.fake.Calls()[0].Model; m != "jev-1.13.0" {
		t.Errorf("model = %q", m)
	}
	res, err := r.c.Score(context.Background(), "t", map[string]string{"qa": "x"}, "rate it", []string{"low", "mid", "high"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Score < 1.5 || res.Confidence != 0.7 || len(res.Probabilities) != 3 {
		t.Errorf("Score = %+v", res)
	}
}

func TestNotConfiguredNeverCallsOut(t *testing.T) {
	r := newRig(t)
	c := New("", r.fake.BaseURL(), "m", time.Second, nil)
	if c.Configured() {
		t.Fatal("empty key counts as configured")
	}
	_, err := c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()})
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
	if _, err := c.Score(context.Background(), "t", "s", "q", []string{"a", "b"}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Score err = %v", err)
	}
	if r.fake.Count() != 0 {
		t.Errorf("a client without a key sent %d requests", r.fake.Count())
	}
	var nilClient *Client
	if nilClient.Configured() {
		t.Error("a nil client is not configured")
	}
}

func TestLocalValidationRefusesBeforeSending(t *testing.T) {
	r := newRig(t)
	levels := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = "l"
		}
		return out
	}
	cases := map[string][]Q{
		"no questions":         nil,
		"no id":                {NewNoul("", "?")},
		"empty instructions":   {NewNoul("a", "")},
		"duplicate id":         {NewNoul("a", "?"), NewNoul("a", "?")},
		"one score level":      {NewScore("a", "?", levels(1)...)},
		"eleven score levels":  {NewScore("a", "?", levels(11)...)},
		"no options":           {NewChoice("a", "?")},
		"repeated option name": {NewChoice("a", "?", Option{"x", nil}, Option{"x", nil})},
		"half noul criteria":   {{ID: "a", Type: TypeNoul, Instructions: "?", TrueMeans: "t"}},
		"unknown type":         {{ID: "a", Type: "rank", Instructions: "?"}},
	}
	for name, qs := range cases {
		_, err := r.c.Ask(context.Background(), Request{State: "s", Questions: qs})
		if !errors.Is(err, ErrBadRequest) {
			t.Errorf("%s: err = %v, want ErrBadRequest", name, err)
		}
	}
	if _, err := r.c.Ask(context.Background(), Request{State: make(chan int), Questions: threeQuestions()}); !errors.Is(err, ErrBadRequest) {
		t.Errorf("unencodable state: %v", err)
	}
	if r.fake.Count() != 0 {
		t.Errorf("%d invalid requests were sent", r.fake.Count())
	}
}

func TestNoulCriteriaAndTenLevelsAreAccepted(t *testing.T) {
	r := newRig(t)
	lv := make([]any, 10)
	for i := range lv {
		lv[i] = map[string]any{"description": "level"}
	}
	qs := []Q{NewNoul("n", "?").WithCriteria("yes means", "no means"), NewScore("s", map[string]any{"task": "x"}, lv...)}
	if _, err := r.c.Ask(context.Background(), Request{State: []string{"a"}, Questions: qs}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.fake.Calls()[0].Body, `"criteria":{"true":"yes means","false":"no means"}`) {
		t.Errorf("noul criteria not on the wire: %s", r.fake.Calls()[0].Body)
	}
}

func TestRetriesTable(t *testing.T) {
	cases := []struct {
		name         string
		mode         faketypesafe.Mode
		failTimes    int
		maxRetries   int
		wantErr      error
		wantRequests int
		wantAttempts int
	}{
		{"429 then success", faketypesafe.ModeRateLimit, 2, 2, nil, 3, 3},
		{"429 exhausts the retries", faketypesafe.ModeRateLimit, 0, 2, ErrRateLimited, 3, 3},
		{"529 exhausts the retries", faketypesafe.ModeOverloaded, 0, 2, ErrOverloaded, 3, 3},
		{"500 exhausts the retries", faketypesafe.ModeError, 0, 2, ErrUnavailable, 3, 3},
		{"500 once then success", faketypesafe.ModeError, 1, 2, nil, 2, 2},
		{"retries switched off", faketypesafe.ModeRateLimit, 0, 0, ErrRateLimited, 1, 1},
		{"one retry", faketypesafe.ModeError, 0, 1, ErrUnavailable, 2, 2},
		{"401 is not retried", faketypesafe.ModeUnauthorized, 0, 2, ErrUnauthorized, 1, 1},
		{"context overflow is not retried", faketypesafe.ModeTooLarge, 0, 2, ErrTooLarge, 1, 1},
		{"a bad answer is not retried", faketypesafe.ModeMissing, 0, 2, ErrBadResponse, 1, 1},
		{"a non-JSON 200 is not retried", faketypesafe.ModeNotJSON, 0, 2, ErrBadResponse, 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, WithMaxRetries(tc.maxRetries))
			r.fake.SetMode(tc.mode, tc.failTimes)
			resp, err := r.c.Ask(context.Background(), Request{Tag: "t", State: "s", Questions: threeQuestions()})
			if r.fake.Count() != tc.wantRequests {
				t.Errorf("%d requests, want %d", r.fake.Count(), tc.wantRequests)
			}
			if tc.wantErr == nil {
				if err != nil || resp.Attempts != tc.wantAttempts {
					t.Fatalf("err %v attempts %+v, want success after %d", err, resp, tc.wantAttempts)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			var te *Error
			if !errors.As(err, &te) || te.Attempts != tc.wantAttempts {
				t.Errorf("attempts = %+v, want %d", te, tc.wantAttempts)
			}
		})
	}
}

func TestUnrecoverableStatusesAreNotRetriedAndErrorsDoNotLeakTheState(t *testing.T) {
	const secret = "SECRET-RESUME-13800000000"
	r := newRig(t)
	// a 422 as the real API sends it: the body echoes the input
	r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply {
		return &faketypesafe.Reply{Status: 422, Raw: `{"detail":[{"loc":["body","questions","tech","criteria"],"msg":"Field required","type":"missing","input":"` + secret + `"}]}`}
	})
	_, err := r.c.Ask(context.Background(), Request{State: secret, Questions: threeQuestions()})
	if !errors.Is(err, ErrBadRequest) || r.fake.Count() != 1 {
		t.Fatalf("422: err %v, requests %d; want ErrBadRequest, not retried", err, r.fake.Count())
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "13800000000") {
		t.Errorf("error text carries the request content: %v", err)
	}
	if !strings.Contains(err.Error(), "body.questions.tech.criteria (missing)") {
		t.Errorf("error lacks the field path: %v", err)
	}
	for status, want := range map[int]error{413: ErrTooLarge, 415: ErrBadRequest, 403: ErrUnauthorized, 404: ErrBadRequest} {
		r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply {
			return &faketypesafe.Reply{Status: status, Raw: `{"detail":"` + secret + `"}`}
		})
		_, err := r.c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()})
		if !errors.Is(err, want) || strings.Contains(err.Error(), secret) {
			t.Errorf("status %d: %v, want %v without the body", status, err, want)
		}
	}
}

func TestBackoffAndRetryAfter(t *testing.T) {
	r := newRig(t, WithMaxRetries(4), WithBackoff(500*time.Millisecond, 2*time.Second))
	r.fake.SetMode(faketypesafe.ModeError, 4)
	if _, err := r.c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()}); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 2 * time.Second}
	if got := r.waits(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("waits = %v, want doubling up to the cap: %v", got, want)
	}

	r = newRig(t)
	r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply {
		if r.fake.Count() == 1 {
			return &faketypesafe.Reply{Status: 429, Headers: map[string]string{"Retry-After": "3"}}
		}
		if r.fake.Count() == 2 {
			return &faketypesafe.Reply{Status: 429, Headers: map[string]string{"Retry-After-Ms": "250"}}
		}
		return nil
	})
	if _, err := r.c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()}); err != nil {
		t.Fatal(err)
	}
	if got := r.waits(); len(got) != 2 || got[0] != 3*time.Second || got[1] != 250*time.Millisecond {
		t.Errorf("waits = %v, want the service's Retry-After (3s) then retry-after-ms (250ms) instead of the backoff", got)
	}
}

func TestBackoffJitterOnlyShortens(t *testing.T) {
	c := New("k", "http://x", "m", time.Second, nil, WithBackoff(time.Second, 8*time.Second))
	c.jitter = func() float64 { return 1 }
	if d := c.backoffFor(1); d != 750*time.Millisecond {
		t.Errorf("max jitter on 1s = %v, want 750ms (25%% subtracted)", d)
	}
	c.jitter = func() float64 { return 0 }
	if d := c.backoffFor(5); d != 8*time.Second {
		t.Errorf("1s doubled 4 times = %v, want the 8s cap", d)
	}
}

func TestRetryAfterHeaderParsing(t *testing.T) {
	future := time.Now().Add(10 * time.Second).UTC().Format(http.TimeFormat)
	for name, tc := range map[string]struct {
		h        map[string]string
		min, max time.Duration
	}{
		"seconds":            {map[string]string{"Retry-After": "2"}, 2 * time.Second, 2 * time.Second},
		"fractional":         {map[string]string{"Retry-After": "0.5"}, 500 * time.Millisecond, 500 * time.Millisecond},
		"ms header wins":     {map[string]string{"Retry-After": "9", "Retry-After-Ms": "40"}, 40 * time.Millisecond, 40 * time.Millisecond},
		"capped":             {map[string]string{"Retry-After": "3600"}, maxRetryAfter, maxRetryAfter},
		"http date":          {map[string]string{"Retry-After": future}, 5 * time.Second, 10 * time.Second},
		"garbage":            {map[string]string{"Retry-After": "soon"}, -1, -1},
		"negative":           {map[string]string{"Retry-After": "-5"}, -1, -1},
		"absent":             {nil, -1, -1},
		"zero means at once": {map[string]string{"Retry-After": "0"}, 0, 0},
	} {
		h := http.Header{}
		for k, v := range tc.h {
			h.Set(k, v)
		}
		if got := retryAfter(h); got < tc.min || got > tc.max {
			t.Errorf("%s: %v, want %v..%v", name, got, tc.min, tc.max)
		}
	}
}

func TestTimeoutIsTypedAndNotRetried(t *testing.T) {
	r := newRig(t)
	r.c.timeout = 80 * time.Millisecond
	r.fake.SetMode(faketypesafe.ModeHang, 0)
	_, err := r.c.Ask(context.Background(), Request{Tag: "t", State: "s", Questions: threeQuestions()})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if r.fake.Count() != 1 || len(r.waits()) != 0 {
		t.Errorf("a timeout was retried: %d requests, waits %v", r.fake.Count(), r.waits())
	}
}

func TestCallerCancellationAndDeadline(t *testing.T) {
	r := newRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply {
		cancel() // the request has arrived: the caller gives up while the service hangs
		return &faketypesafe.Reply{Hang: true}
	})
	_, err := r.c.Ask(ctx, Request{State: "s", Questions: threeQuestions()})
	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimeout) {
		t.Errorf("cancelled by the caller: %v, want context.Canceled and not a timeout", err)
	}

	r = newRig(t)
	r.fake.SetMode(faketypesafe.ModeHang, 0)
	dctx, dcancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer dcancel()
	if _, err := r.c.Ask(dctx, Request{State: "s", Questions: threeQuestions()}); !errors.Is(err, ErrTimeout) {
		t.Errorf("caller deadline: %v, want ErrTimeout", err)
	}
}

func TestNoRetryWaitBeyondTheCallersDeadline(t *testing.T) {
	r := newRig(t)
	r.fake.SetMode(faketypesafe.ModeRateLimit, 0)
	r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply {
		return &faketypesafe.Reply{Status: 429, Headers: map[string]string{"Retry-After": "20"}}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := r.c.Ask(ctx, Request{State: "s", Questions: threeQuestions()})
	if !errors.Is(err, ErrRateLimited) || r.fake.Count() != 1 || len(r.waits()) != 0 {
		t.Errorf("err %v requests %d waits %v: a 20s wait cannot fit a 2s deadline, report at once", err, r.fake.Count(), r.waits())
	}
}

func TestBadAnswersAreRejected(t *testing.T) {
	r := newRig(t)
	bad := map[string]*faketypesafe.Reply{
		"wrong type":         {Answers: map[string]faketypesafe.Answer{"injection": faketypesafe.ScoreAnswer(1, nil, 0.5)}},
		"noul out of range":  {Answers: map[string]faketypesafe.Answer{"injection": faketypesafe.NoulAnswer(1.5)}},
		"choice not offered": {Answers: map[string]faketypesafe.Answer{"direction": faketypesafe.ChoiceAnswer("devops", map[string]float64{"backend": 1}, 0.5)}},
		"choice probability for an unknown option": {Answers: map[string]faketypesafe.Answer{"direction": faketypesafe.ChoiceAnswer("backend", map[string]float64{"x": 1}, 0.5)}},
		"choice without confidence":                {Answers: map[string]faketypesafe.Answer{"direction": {Type: "choice", Choice: "backend"}}},
		"score above its levels":                   {Answers: map[string]faketypesafe.Answer{"tech": faketypesafe.ScoreAnswer(4, map[string]float64{"0": 1}, 0.5)}},
		"score probability for level 9":            {Answers: map[string]faketypesafe.Answer{"tech": faketypesafe.ScoreAnswer(1, map[string]float64{"9": 1}, 0.5)}},
		"confidence above 1":                       {Answers: map[string]faketypesafe.Answer{"tech": faketypesafe.ScoreAnswer(1, map[string]float64{"1": 1}, 1.2)}},
		"missing answer":                           {Drop: []string{"direction"}},
		"not json":                                 {Raw: "<html>"},
		"empty object":                             {Raw: "{}"},
		"oversized body":                           {Raw: `{"model":"m","pad":"` + strings.Repeat("x", maxResponseBytes) + `"}`},
	}
	for name, reply := range bad {
		r.fake.Script(func(faketypesafe.Request) *faketypesafe.Reply { return reply })
		_, err := r.c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()})
		if !errors.Is(err, ErrBadResponse) {
			t.Errorf("%s: err = %v, want ErrBadResponse", name, err)
		}
	}
}

func TestLowConfidenceIsReturnedNotHidden(t *testing.T) {
	r := newRig(t)
	r.fake.SetMode(faketypesafe.ModeLowConf, 0)
	resp, err := r.c.Ask(context.Background(), Request{State: "s", Questions: threeQuestions()})
	if err != nil {
		t.Fatal(err)
	}
	n, _ := resp.Noul("injection")
	c, _ := resp.Choice("direction")
	s, _ := resp.Score("tech")
	if n.P != 0.5 || n.Confidence() != 0 || c.Confidence != 0 || s.Confidence != 0 {
		t.Errorf("the caller must see the low confidence: noul %+v choice %+v score %+v", n, c, s)
	}
}

func TestStatsPerTag(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	_, _ = r.c.Ask(ctx, Request{Tag: "b", State: "s", Questions: threeQuestions()})
	r.fake.SetMode(faketypesafe.ModeRateLimit, 1)
	_, _ = r.c.Ask(ctx, Request{Tag: "a", State: "s", Questions: threeQuestions()[:1]})
	r.fake.SetMode(faketypesafe.ModeError, 0)
	_, _ = r.c.Ask(ctx, Request{Tag: "a", State: "s", Questions: threeQuestions()[:1]})
	st := r.c.Stats()
	if len(st) != 2 || st[0].Tag != "a" || st[1].Tag != "b" {
		t.Fatalf("stats = %+v", st)
	}
	if a := st[0]; a.Calls != 5 || a.Succeeded != 1 || a.Failed != 1 || a.Questions != 1 || a.InputTokens == 0 {
		t.Errorf("tag a = %+v (2 requests for the 429+success, 3 for the failing call)", a)
	}
	if b := st[1]; b.Calls != 1 || b.Questions != 3 {
		t.Errorf("tag b = %+v", b)
	}
}

func TestAskAllKeepsOrderBoundsConcurrencyAndIsolatesFailures(t *testing.T) {
	r := newRig(t)
	var inFlight, peak atomic.Int32
	r.fake.Script(func(req faketypesafe.Request) *faketypesafe.Reply {
		n := inFlight.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		time.Sleep(15 * time.Millisecond) // lets requests overlap; only the bound is asserted
		inFlight.Add(-1)
		if strings.Contains(req.State(), "boom") {
			return &faketypesafe.Reply{Status: 400, Raw: `{"detail":"max_tokens_exceeded"}`}
		}
		// a different answer per request, so that the order of the results can be checked
		return &faketypesafe.Reply{Answers: map[string]faketypesafe.Answer{"injection": faketypesafe.NoulAnswer(float64(strings.Index("abcdefg", req.State())+1) / 10)}}
	})
	var reqs []Request
	for _, s := range []string{"a", "b", "boom", "d", "e", "f", "g"} {
		reqs = append(reqs, Request{Tag: "t", State: s, Questions: threeQuestions()[:1]})
	}
	res := r.c.AskAll(context.Background(), reqs, 2)
	if len(res) != len(reqs) {
		t.Fatalf("%d results", len(res))
	}
	for i, x := range res {
		if i == 2 {
			if !errors.Is(x.Err, ErrTooLarge) {
				t.Errorf("result 2: %v", x.Err)
			}
			continue
		}
		if x.Err != nil || x.Response == nil {
			t.Errorf("result %d: %v (one failure must not stop the others)", i, x.Err)
			continue
		}
		if n, _ := x.Response.Noul("injection"); n.P != float64(i+1)/10 {
			t.Errorf("result %d holds the answer of another request (p=%v): order lost", i, n.P)
		}
	}
	if peak.Load() > 2 {
		t.Errorf("%d requests in flight, want at most 2", peak.Load())
	}
}

package faketypesafe

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func post(t *testing.T, s *Server, key, body string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, s.BaseURL()+"/systemone", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	cl := &http.Client{Timeout: 5 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

const threeQ = `{"model":"m","state":"x 13800000000","questions":{
 "z":{"type":"noul","instructions":"yes?"},
 "a":{"type":"choice","instructions":"which","criteria":{"zeta":"last letter","alpha":"first"}},
 "m":{"type":"score","instructions":"how much","criteria":["none","some","lots"]}}}`

func TestDefaultAnswersAndRecordedOrder(t *testing.T) {
	s := Start()
	defer s.Close()
	st, _, body := post(t, s, "k", threeQ)
	if st != 200 {
		t.Fatalf("status %d: %s", st, body)
	}
	var out struct {
		Model   string
		Answers map[string]Answer
		Usage   struct{ Input_tokens int }
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if *out.Answers["z"].Noul != 0.9 || out.Answers["z"].Confidence != nil {
		t.Errorf("noul = %+v (no confidence on a Noul, like the real API)", out.Answers["z"])
	}
	if out.Answers["a"].Choice != "zeta" { // the FIRST option as sent, not alphabetical
		t.Errorf("choice = %q, want the first option in the order sent", out.Answers["a"].Choice)
	}
	if sc := out.Answers["m"]; sc.Probabilities["2"] != 0.8 || *sc.Score < 1.5 || *sc.Score > 2 {
		t.Errorf("score = %+v", sc)
	}
	calls := s.Calls()
	if len(calls) != 1 || calls[0].Model != "m" || calls[0].State() != "x 13800000000" {
		t.Fatalf("calls = %+v", calls)
	}
	var ids []string
	for _, q := range calls[0].Questions {
		ids = append(ids, q.ID)
	}
	if strings.Join(ids, ",") != "z,a,m" || strings.Join(calls[0].Questions[1].Options, ",") != "zeta,alpha" || calls[0].Questions[2].Levels != 3 {
		t.Errorf("recorded questions lost their order: %+v", calls[0].Questions)
	}
}

func TestValidatesLikeTheRealAPI(t *testing.T) {
	s := Start()
	defer s.Close()
	if st, _, _ := post(t, s, "", threeQ); st != 401 {
		t.Errorf("no key: %d, want 401", st)
	}
	s.Key = "right"
	if st, _, _ := post(t, s, "wrong", threeQ); st != 401 {
		t.Errorf("wrong key: %d, want 401", st)
	}
	s.Key = ""
	for name, body := range map[string]string{
		"not json":      `nope`,
		"no questions":  `{"model":"m","state":"x","questions":{}}`,
		"no state":      `{"model":"m","questions":{"q":{"type":"noul","instructions":"?"}}}`,
		"unknown type":  `{"model":"m","state":"x","questions":{"q":{"type":"rank","instructions":"?"}}}`,
		"11 levels":     `{"model":"m","state":"x","questions":{"q":{"type":"score","instructions":"?","criteria":["1","2","3","4","5","6","7","8","9","10","11"]}}}`,
		"empty choices": `{"model":"m","state":"x","questions":{"q":{"type":"choice","instructions":"?","criteria":{}}}}`,
	} {
		st, _, resp := post(t, s, "k", body)
		if st != 422 {
			t.Errorf("%s: status %d (%s), want 422", name, st, resp)
		}
		if strings.Contains(resp, "13800000000") {
			t.Errorf("%s: the 422 body echoes the input", name)
		}
	}
}

func TestModesApplyForTheNextNRequestsThenRecover(t *testing.T) {
	s := Start()
	defer s.Close()
	s.SetMode(ModeRateLimit, 2)
	for i := 0; i < 2; i++ {
		st, h, _ := post(t, s, "k", threeQ)
		if st != 429 || h.Get("Retry-After") != "0" {
			t.Fatalf("request %d: %d %q, want 429 with Retry-After 0", i, st, h.Get("Retry-After"))
		}
	}
	if st, _, _ := post(t, s, "k", threeQ); st != 200 {
		t.Errorf("after the 2 scripted failures: %d, want 200", st)
	}
	for mode, want := range map[Mode]int{ModeError: 500, ModeOverloaded: 529, ModeUnauthorized: 401, ModeTooLarge: 400} {
		s.SetMode(mode, 1)
		if st, _, _ := post(t, s, "k", threeQ); st != want {
			t.Errorf("%s: %d, want %d", mode, st, want)
		}
	}
	s.SetMode(ModeMissing, 1)
	_, _, body := post(t, s, "k", threeQ)
	if strings.Contains(body, `"m":`) || !strings.Contains(body, `"z":`) {
		t.Errorf("missing_answer must drop only the last question: %s", body)
	}
	s.SetMode(ModeNotJSON, 1)
	if _, _, body := post(t, s, "k", threeQ); json.Valid([]byte(body)) {
		t.Errorf("not_json answered valid JSON: %s", body)
	}
	s.SetMode(ModeLowConf, 1)
	_, _, body = post(t, s, "k", threeQ)
	if !strings.Contains(body, `"noul":0.5`) || !strings.Contains(body, `"confidence":0`) {
		t.Errorf("low_confidence: %s", body)
	}
}

func TestScriptFixedAnswerAndReset(t *testing.T) {
	s := Start()
	defer s.Close()
	s.SetAnswer("z", NoulAnswer(0.12))
	_, _, body := post(t, s, "k", threeQ)
	if !strings.Contains(body, `"noul":0.12`) {
		t.Errorf("fixed answer missing: %s", body)
	}
	s.Script(func(r Request) *Reply {
		if strings.Contains(r.State(), "13800000000") {
			return &Reply{Status: 503}
		}
		return nil
	})
	if st, _, _ := post(t, s, "k", threeQ); st != 503 {
		t.Errorf("script ignored: %d", st)
	}
	s.Reset()
	st, _, body := post(t, s, "k", threeQ)
	if st != 200 || strings.Contains(body, `"noul":0.12`) || s.Count() != 1 {
		t.Errorf("Reset left state behind: %d %s count=%d", st, body, s.Count())
	}
}

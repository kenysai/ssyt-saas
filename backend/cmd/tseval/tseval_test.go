package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
)

// Every run here talks to the fake TypeSafe service; the real one is never reachable from these tests (the real
// client is only built in main).

type env struct {
	t    *testing.T
	fake *faketypesafe.Server
	dir  string // a .local/eval directory
	out  bytes.Buffer
	err  bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, fake: faketypesafe.Start(), dir: filepath.Join(t.TempDir(), ".local", "eval")}
	t.Cleanup(e.fake.Close)
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) write(name, content string) string {
	e.t.Helper()
	p := filepath.Join(e.dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) run(key string, args ...string) int {
	e.out.Reset()
	e.err.Reset()
	getenv := func(k string) string {
		if k == "TYPESAFE_API_KEY" {
			return key
		}
		return ""
	}
	return run(args, &e.out, &e.err, getenv, func(key, model string, timeout time.Duration) *typesafe.Client {
		return typesafe.New(key, e.fake.BaseURL(), model, timeout, nil, typesafe.WithMaxRetries(0))
	})
}

const choiceSpec = `{"name":"entity","kind":"choice","instructions":"Are ` + "`a` and `b`" + ` the same organisation?",
 "options":[{"name":"same","description":"the same organisation"},{"name":"related","description":"same group"},{"name":"different"}]}`

func TestRefusesWithoutARealKeyAndSendsNothing(t *testing.T) {
	e := newEnv(t)
	spec := e.write("s.json", choiceSpec)
	data := e.write("d.csv", "id,state,label\n1,x,same\n")
	for _, key := range []string{"", "  ", "fake-ts-key", "TEST-key", "dummy", "xxxx", "your-key-here", "changeme"} {
		if code := e.run(key, "-spec", spec, "-data", data); code != 2 || !strings.Contains(e.err.String(), "TYPESAFE_API_KEY") || e.out.Len() != 0 {
			t.Errorf("key %q: exit %d, stderr %q, stdout %q: must refuse", key, code, e.err.String(), e.out.String())
		}
	}
	if e.fake.Count() != 0 {
		t.Errorf("%d requests were sent without a real key", e.fake.Count())
	}
}

func TestRefusesFilesOutsideDotLocalAndBadInputBeforeSpending(t *testing.T) {
	e := newEnv(t)
	spec := e.write("s.json", choiceSpec)
	good := e.write("d.csv", "id,state,label\n1,x,same\n")
	outside := filepath.Join(t.TempDir(), "d.csv")
	_ = os.WriteFile(outside, []byte("id,state,label\n1,x,same\n"), 0o600)
	bad := map[string][]string{
		"data outside .local": {"-spec", spec, "-data", outside},
		"spec outside .local": {"-spec", outside, "-data", good},
		"missing flags":       {},
		"unknown label":       {"-spec", spec, "-data", e.write("bad-label.csv", "id,state,label\n1,x,same\n2,y,maybe\n")},
		"no label column":     {"-spec", spec, "-data", e.write("nolabel.csv", "id,state\n1,x\n")},
		"empty state":         {"-spec", spec, "-data", e.write("nostate.json", `[{"id":1,"state":"","label":"same"}]`)},
		"bad spec kind":       {"-spec", e.write("k.json", `{"kind":"rank","instructions":"?"}`), "-data", good},
		"one score level":     {"-spec", e.write("l.json", `{"kind":"score","instructions":"?","levels":["a"]}`), "-data", good},
		"unknown spec field":  {"-spec", e.write("u.json", `{"kind":"noul","instructions":"?","oops":1}`), "-data", good},
	}
	for name, args := range bad {
		if code := e.run("ts_real_key_123", args...); code != 2 {
			t.Errorf("%s: exit %d (%s), want 2", name, code, e.err.String())
		}
	}
	if e.fake.Count() != 0 {
		t.Errorf("%d requests were sent for input that is invalid", e.fake.Count())
	}
}

func TestUnderLocal(t *testing.T) {
	for p, want := range map[string]bool{
		"/a/.local/eval/x.csv": true, ".local/x.csv": true, "/a/.local/x/y/z.json": true,
		"/a/local/x.csv": false, "/a/x.csv": false, "/a/.localx/x.csv": false, "/a/.local": false, "/a/.local/../x.csv": false,
	} {
		if got := underLocal(p); got != want {
			t.Errorf("underLocal(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestChoiceRunPrintsAccuracyMatrixAndThresholdTables(t *testing.T) {
	e := newEnv(t)
	// row label / what the fake answers / confidence: a, b right and sure; c wrong and sure; d right but unsure; e wrong and unsure
	script := map[string]faketypesafe.Answer{
		"a": faketypesafe.ChoiceAnswer("same", map[string]float64{"same": 0.95}, 0.9),
		"b": faketypesafe.ChoiceAnswer("different", map[string]float64{"different": 0.9}, 0.8),
		"c": faketypesafe.ChoiceAnswer("same", map[string]float64{"same": 0.9}, 0.8),
		"d": faketypesafe.ChoiceAnswer("related", map[string]float64{"related": 0.4}, 0.2),
		"e": faketypesafe.ChoiceAnswer("different", map[string]float64{"different": 0.4}, 0.2),
	}
	e.fake.Script(func(r faketypesafe.Request) *faketypesafe.Reply {
		return &faketypesafe.Reply{Answers: map[string]faketypesafe.Answer{"q": script[strings.Trim(r.State(), `"`)]}}
	})
	spec := e.write("s.json", choiceSpec)
	data := e.write("d.json", `[{"id":"a","state":"a","label":"same"},{"id":"b","state":"b","label":"different"},{"id":"c","state":"c","label":"related"},{"id":"d","state":"d","label":"related"},{"id":"e","state":"e","label":"same"}]`)
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data, "-concurrency", "2"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.err.String())
	}
	out := e.out.String()
	out = strings.Join(strings.Fields(out), " ")
	for _, want := range []string{
		"== entity (choice) ==", "rows 5, answered 5, failed 0",
		"accuracy: 60.0% (3 of 5)",
		"fake-jev-1.0.0",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	flat := strings.Join(strings.Fields(out), " ")
	// bins: 0.9-1.0 holds a (right); 0.8-0.9 holds b (right) and c (wrong); 0.2-0.3 holds d (right) and e (wrong)
	for _, want := range []string{"0.9-1.0 1 100.0%", "0.8-0.9 2 50.0%", "0.2-0.3 2 50.0%"} {
		if !strings.Contains(flat, want) {
			t.Errorf("confidence bins lack %q:\n%s", want, out)
		}
	}
	// threshold 0.8 covers a, b, c = 3 of 5 rows (60%), 2 of them right (66.7%); 0.9 covers only a; 0.0 is everything
	for _, want := range []string{"0.8 60.0% 66.7% 3", "0.9 20.0% 100.0% 1", "0.0 100.0% 60.0% 5"} {
		if !strings.Contains(flat, want) {
			t.Errorf("threshold table lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "same") || !strings.Contains(out, "related") {
		t.Errorf("matrix lacks the classes:\n%s", out)
	}
	if !strings.Contains(e.err.String(), "sends them to TypeSafe") {
		t.Errorf("the tool must say that it sends the rows out: %q", e.err.String())
	}
}

func TestAnalyzeScoreAndNoulStatistics(t *testing.T) {
	spec := &Spec{Name: "s", Kind: "score", Instructions: "?", Levels: []any{"a", "b", "c", "d"}}
	mk := func(label string, pred string, raw, conf float64) Outcome {
		return Outcome{Row: Row{Label: label}, Pred: pred, Raw: raw, Conf: conf}
	}
	outs := []Outcome{mk("0", "0", 0.2, 0.9), mk("1", "1", 1.1, 0.9), mk("2", "3", 2.6, 0.5), mk("3", "1", 1.4, 0.3), {Err: typesafe.ErrRateLimited}}
	r := analyze(spec, outs, map[string]bool{"m": true}, 1000)
	if r.Answered != 4 || r.Errors["rate limited"] != 1 || r.Correct != 2 || r.Within1 != 3 {
		t.Fatalf("report = %+v", r)
	}
	if math.Abs(r.MAE-(0.2+0.1+0.6+1.6)/4) > 1e-9 {
		t.Errorf("MAE = %v", r.MAE)
	}
	// labels 0,1,2,3 against scores 0.2,1.1,2.6,1.4: ranks 1,2,3,4 against 1,2,4,3 => rho = 0.8
	if math.Abs(r.Spearman-0.8) > 1e-9 {
		t.Errorf("Spearman = %v, want 0.8", r.Spearman)
	}
	if r.Matrix[3][1] != 1 || r.Matrix[2][3] != 1 {
		t.Errorf("matrix = %v", r.Matrix)
	}
	if r.Table[3].T != 0.5 || r.Table[3].Covered != 3 || r.Table[3].Correct != 2 {
		t.Errorf("threshold 0.5 row = %+v, want 3 covered, 2 correct", r.Table[3])
	}

	noul := &Spec{Name: "n", Kind: "noul", Instructions: "?"}
	nm := func(label string, p float64) Outcome {
		pred := "false"
		if p >= 0.5 {
			pred = "true"
		}
		return Outcome{Row: Row{Label: label}, Pred: pred, Raw: p, Conf: typesafe.NoulConfidence(p)}
	}
	r = analyze(noul, []Outcome{nm("true", 0.95), nm("true", 0.6), nm("false", 0.8), nm("true", 0.2), nm("false", 0.1)}, map[string]bool{"m": true}, 0)
	// say yes at p >= 0.7: yes for 0.95 (TP) and 0.8 (FP); the true rows at 0.6 and 0.2 are missed (2 FN)
	var row NoulRow
	for _, x := range r.NoulTable {
		if x.T == 0.7 {
			row = x
		}
	}
	if row.TP != 1 || row.FP != 1 || row.FN != 2 || row.Precision != 0.5 || math.Abs(row.Recall-1.0/3) > 1e-9 {
		t.Errorf("noul table at 0.7 = %+v", row)
	}
}

func TestSpearmanWithTiesAndConstantSide(t *testing.T) {
	if got := spearman([]float64{1, 2, 3, 4}, []float64{1, 2, 3, 4}); math.Abs(got-1) > 1e-9 {
		t.Errorf("identical order = %v", got)
	}
	if got := spearman([]float64{1, 2, 3, 4}, []float64{4, 3, 2, 1}); math.Abs(got+1) > 1e-9 {
		t.Errorf("reversed = %v", got)
	}
	if got := spearman([]float64{1, 1, 2, 2}, []float64{1, 2, 3, 4}); got < 0.8 || got > 0.95 {
		t.Errorf("ties = %v", got)
	}
	if got := spearman([]float64{1, 1, 1}, []float64{1, 2, 3}); !math.IsNaN(got) {
		t.Errorf("constant side = %v, want NaN", got)
	}
}

func TestMaskIsOnByDefaultAndNamedColumnsBecomeTheState(t *testing.T) {
	e := newEnv(t)
	spec := e.write("s.json", `{"kind":"noul","instructions":"Is `+"`a`"+` the same as `+"`b`"+`?"}`)
	data := e.write("d.csv", "id,a_name,b_name,label\n1,张三 13800138000,李四 x@y.com,yes\n")
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data); code != 0 {
		t.Fatalf("exit %d: %s", code, e.err.String())
	}
	state := e.fake.Calls()[0].StateJSON
	if strings.Contains(state, "13800138000") || strings.Contains(state, "x@y.com") || !strings.Contains(state, `"a_name"`) || !strings.Contains(state, "[电话]") {
		t.Errorf("state sent = %s: columns must become named fields, masked", state)
	}
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data, "-no-mask"); code != 0 {
		t.Fatal(e.err.String())
	}
	if !strings.Contains(e.fake.Calls()[1].StateJSON, "13800138000") {
		t.Errorf("-no-mask must send the text as it is")
	}
}

func TestModelOrderAndLimitAndFailuresAreReported(t *testing.T) {
	e := newEnv(t)
	spec := e.write("s.json", `{"kind":"noul","instructions":"?","model":"jev-1.13.0"}`)
	data := e.write("d.csv", "id,state,label\n1,a,yes\n2,b,no\n3,c,yes\n")
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data, "-limit", "2"); code != 0 {
		t.Fatal(e.err.String())
	}
	if e.fake.Count() != 2 || e.fake.Calls()[0].Model != "jev-1.13.0" {
		t.Errorf("limit/model: %d calls, model %q", e.fake.Count(), e.fake.Calls()[0].Model)
	}
	e.fake.Reset()
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data, "-model", "jev-1.14.0"); code != 0 || e.fake.Calls()[0].Model != "jev-1.14.0" {
		t.Errorf("-model must win over the spec: %q", e.fake.Calls()[0].Model)
	}
	e.fake.Reset()
	e.fake.SetMode(faketypesafe.ModeError, 0)
	if code := e.run("ts_real_key_123", "-spec", spec, "-data", data); code != 0 {
		t.Fatal(e.err.String())
	}
	if out := e.out.String(); !strings.Contains(out, "failed 3") || !strings.Contains(out, "service unavailable x3") || !strings.Contains(out, "nothing was answered") {
		t.Errorf("failures not reported:\n%s", out)
	}
}

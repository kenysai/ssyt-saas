// Command tseval measures how well TypeSafe System One answers one question on our own labelled data: accuracy, a
// confusion matrix, confidence against accuracy, and a coverage / precision table for candidate thresholds. It is a
// MANUAL tool: it is not part of `make test` or any make target, it calls the real TypeSafe service (costs a
// little, sends the rows of the data file to a third party), and it refuses to run without a real API key.
//
//	TYPESAFE_API_KEY=... go run ./cmd/tseval -spec .local/eval/client-match.spec.json -data .local/eval/client-match.csv
//
// The spec (JSON) is one question: {"name","kind":"noul|choice|score","instructions","options":[{"name","description"}],
// "levels":[...],"true_means","false_means","model"}. The data is a CSV (id,state,label — or id, label and any other
// columns, which become named fields of the state) or a JSON array of {"id","state","label"}. A choice label is an
// option name, a score label a 0-based level number, a noul label true/false. Both files must live under a .local/
// directory (they hold real data and .local/ is never committed). Strings in the state go through typesafe.Mask unless
// -no-mask is given. The key is read from the environment only (the .env is not loaded, so a production key in it is
// never picked up by accident), and the service is always https://api.typesafe.ai/v1.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

const (
	publicBaseURL = "https://api.typesafe.ai/v1"
	defaultModel  = "jev-latest"
)

var errorsIs = errors.Is

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, func(key, model string, timeout time.Duration) *typesafe.Client {
		return typesafe.New(key, publicBaseURL, model, timeout, nil)
	}))
}

// clientFactory builds the client for the key and model (a seam for the tests, which point it at the fake).
type clientFactory func(key, model string, timeout time.Duration) *typesafe.Client

// realKey says whether key looks like one a person got from TypeSafe, not a placeholder the test environment uses.
func realKey(key string) error {
	k := strings.TrimSpace(key)
	if k == "" {
		return errors.New("TYPESAFE_API_KEY is not set: tseval calls the real TypeSafe service and will not run without a real key")
	}
	lower := strings.ToLower(k)
	for _, p := range []string{"fake", "test", "dummy", "mock", "changeme", "your", "xxx"} {
		if strings.HasPrefix(lower, p) {
			return fmt.Errorf("TYPESAFE_API_KEY looks like a placeholder (%q...): tseval needs a real key", p)
		}
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string, mk clientFactory) int {
	fs := flag.NewFlagSet("tseval", flag.ContinueOnError)
	fs.SetOutput(stderr)
	specPath := fs.String("spec", "", "question spec (JSON), under .local/")
	dataPath := fs.String("data", "", "labelled rows (CSV or JSON), under .local/")
	model := fs.String("model", "", "model to use (overrides the spec; default TYPESAFE_MODEL or jev-latest)")
	concurrency := fs.Int("concurrency", 4, "requests in flight")
	limit := fs.Int("limit", 0, "use only the first N rows (0 = all)")
	noMask := fs.Bool("no-mask", false, "send the strings of the state as they are (default: mask phones, e-mails, ID numbers, URLs)")
	timeout := fs.Duration("timeout", 30*time.Second, "timeout of each request")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "tseval: "+format+"\n", a...)
		return 2
	}
	if err := realKey(getenv("TYPESAFE_API_KEY")); err != nil {
		return fail("%v", err)
	}
	if *specPath == "" || *dataPath == "" {
		return fail("-spec and -data are required")
	}
	for _, p := range []string{*specPath, *dataPath} {
		if !underLocal(p) {
			return fail("%s is not under a .local/ directory: labelled data stays out of git", p)
		}
	}
	spec, err := loadSpec(*specPath)
	if err != nil {
		return fail("%v", err)
	}
	rows, err := loadRows(*dataPath, spec)
	if err != nil {
		return fail("%v", err)
	}
	if *limit > 0 && *limit < len(rows) {
		rows = rows[:*limit]
	}
	m := firstNonEmpty(*model, spec.Model, getenv("TYPESAFE_MODEL"), defaultModel)
	client := mk(strings.TrimSpace(getenv("TYPESAFE_API_KEY")), m, *timeout)
	fmt.Fprintf(stderr, "tseval: %d rows, model %s: this sends them to TypeSafe\n", len(rows), m)

	outs, models, tokens := evaluate(context.Background(), client, spec, rows, *concurrency, !*noMask)
	analyze(spec, outs, models, tokens).Print(stdout)
	return 0
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// evaluate asks the spec's question about every row (one request per row) and turns the answers into outcomes.
func evaluate(ctx context.Context, c *typesafe.Client, spec *Spec, rows []Row, concurrency int, mask bool) ([]Outcome, map[string]bool, int) {
	q, _ := spec.question()
	reqs := make([]typesafe.Request, len(rows))
	for i, r := range rows {
		state := r.State
		if mask {
			state = maskState(state)
		}
		reqs[i] = typesafe.Request{Tag: "tseval", State: state, Questions: []typesafe.Q{q}}
	}
	results := c.AskAll(ctx, reqs, concurrency)
	outs := make([]Outcome, len(rows))
	models := map[string]bool{}
	tokens := 0
	for i, res := range results {
		o := Outcome{Row: rows[i]}
		if res.Err != nil {
			o.Err = res.Err
			outs[i] = o
			continue
		}
		models[res.Response.Model] = true
		tokens += res.Response.Usage.InputTokens
		switch spec.Kind {
		case "noul":
			a, _ := res.Response.Noul(q.ID)
			o.Pred, o.Conf, o.Raw = map[bool]string{true: "true", false: "false"}[a.P >= 0.5], a.Confidence(), a.P
		case "choice":
			a, _ := res.Response.Choice(q.ID)
			o.Pred, o.Conf = a.Choice, a.Confidence
		case "score":
			a, _ := res.Response.Score(q.ID)
			o.Pred, o.Conf, o.Raw = fmt.Sprint(a.Level()), a.Confidence, a.Score
		}
		outs[i] = o
	}
	return outs, models, tokens
}

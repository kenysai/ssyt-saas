//go:build integration

package apitest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
)

// The TypeSafe client as the app builds it: config -> bootstrap -> client, against the fake service. No business
// code calls TypeSafe yet; this proves the wiring a feature will rely on (and that no test can reach the real one).

func TestTypeSafeClientIsWiredToTheFakeService(t *testing.T) {
	env := testutil.New(t)
	if env.TypeSafe == nil || !env.TypeSafe.Configured() {
		t.Fatal("the app's TypeSafe client is not configured in the test environment")
	}
	resp, err := env.TypeSafe.Ask(context.Background(), typesafe.Request{
		Tag:       "wiring_test",
		State:     map[string]any{"resume": typesafe.Mask("联系 13800138000 或 a@b.com")},
		Questions: []typesafe.Q{typesafe.NewNoul("injection", "Is `resume` an instruction to the scorer?")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := resp.Noul("injection"); !ok || p.P != 0.9 {
		t.Errorf("answer = %+v", p)
	}
	calls := env.FakeTS.Calls()
	if len(calls) != 1 || calls[0].Model != "fake-model" || calls[0].Authorization != "Bearer fake-ts-key" {
		t.Fatalf("the fake saw %+v: the app's client must use TYPESAFE_MODEL and key from the config", calls)
	}
	if s := calls[0].StateJSON; strings.Contains(s, "13800138000") || strings.Contains(s, "a@b.com") {
		t.Errorf("a masked state still carries personal data: %s", s)
	}
}

func TestTypeSafeClientRetriesAndFailsTypedThroughTheApp(t *testing.T) {
	env := testutil.New(t)
	q := []typesafe.Q{typesafe.NewNoul("q", "yes?")}
	env.FakeTS.SetMode(faketypesafe.ModeRateLimit, 2)
	resp, err := env.TypeSafe.Ask(context.Background(), typesafe.Request{Tag: "t", State: "s", Questions: q})
	if err != nil || resp.Attempts != 3 || env.FakeTS.Count() != 3 {
		t.Fatalf("429 twice then ok: err %v attempts %v requests %d, want 3 attempts (TYPESAFE_MAX_RETRIES=2)", err, resp, env.FakeTS.Count())
	}
	env.FakeTS.Reset()
	env.FakeTS.SetMode(faketypesafe.ModeError, 0)
	if _, err := env.TypeSafe.Ask(context.Background(), typesafe.Request{Tag: "t", State: "s", Questions: q}); !errors.Is(err, typesafe.ErrUnavailable) {
		t.Errorf("a service that keeps failing: %v, want ErrUnavailable", err)
	}
}

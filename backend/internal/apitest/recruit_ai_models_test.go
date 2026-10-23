//go:build integration

package apitest

import (
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

// The settings page's model list is the gateway's /models, read with the server's key (the guard of the route is
// in TestRecruitRoutesAreGuarded; the 401/403 are repeated here for the one route).

type modelListView struct {
	Models []struct {
		ID string `json:"id"`
	} `json:"models"`
	DefaultModel string `json:"default_model"`
	FetchedAt    string `json:"fetched_at"`
}

func modelIDsOf(v modelListView) []string {
	out := []string{}
	for _, m := range v.Models {
		out = append(out, m.ID)
	}
	return out
}

// Each test starts with a fresh app (testutil.New), so the in-process cache starts empty too.
func TestAIModelsListsChatModelsSortedWithTheEnvDefault(t *testing.T) {
	env := testutil.New(t)
	r := env.Do(t, full, "GET", "/api/recruit/ai-models", nil)
	want(t, r, 200)
	var v modelListView
	r.Decode(t, &v)
	if got := strings.Join(modelIDsOf(v), ","); got != "claude-sonnet-5,deepseek-v4-flash,fake-model" {
		t.Errorf("only chat models, sorted by id: %s", got)
	}
	if v.DefaultModel != "fake-model" || v.FetchedAt == "" {
		t.Errorf("default %q fetched_at %q", v.DefaultModel, v.FetchedAt)
	}
	// the admin (mock token) is let in as well
	want(t, env.Do(t, testutil.Admin, "GET", "/api/recruit/ai-models", nil), 200)
}

func TestAIModelsNeedsTheSettingsPermission(t *testing.T) {
	env := testutil.New(t)
	for who, status := range map[string]int{"anonymous": 401, "noPerm": 403, "recA": 403, "recView": 403} {
		id := map[string]testutil.Identity{"anonymous": testutil.Anonymous, "noPerm": noPerm, "recA": recA, "recView": recView}[who]
		if r := env.Do(t, id, "GET", "/api/recruit/ai-models", nil); r.Status != status {
			t.Errorf("%s: %s", who, r)
		}
	}
	if env.FakeAI.ModelListCalls() != 0 {
		t.Errorf("a refused caller reached the gateway %d times", env.FakeAI.ModelListCalls())
	}
}

// The list is kept: a second ask, even from another user, does not go to the gateway again, and concurrent first
// asks share one request.
func TestAIModelsIsCached(t *testing.T) {
	env := testutil.New(t)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := env.Do(t, full, "GET", "/api/recruit/ai-models", nil); r.Status != 200 {
				t.Errorf("concurrent ask: %s", r)
			}
		}()
	}
	wg.Wait()
	want(t, env.Do(t, testutil.Admin, "GET", "/api/recruit/ai-models", nil), 200)
	if n := env.FakeAI.ModelListCalls(); n != 1 {
		t.Errorf("7 asks cost %d gateway requests, want 1", n)
	}
}

// A gateway that fails gives a stable code and none of its text; the failure is not cached, so the page recovers
// when the gateway does. The API key goes to the gateway only, never into an answer.
func TestAIModelsGatewayFailureDegradesAndKeyStaysSecret(t *testing.T) {
	env := testutil.New(t)
	env.FakeAI.SetModelsStatus(500)
	r := env.Do(t, full, "GET", "/api/recruit/ai-models", nil)
	wantErr(t, r, 502, "RECRUIT_AI_MODELS_UNAVAILABLE")
	if strings.Contains(string(r.Body), "fake gateway failure") || strings.Contains(string(r.Body), "fake-ai-key") {
		t.Errorf("the answer leaks: %s", r.Body)
	}

	env.FakeAI.SetModelsStatus(401) // a gateway that refuses the key is the same stable failure
	wantErr(t, env.Do(t, full, "GET", "/api/recruit/ai-models", nil), 502, "RECRUIT_AI_MODELS_UNAVAILABLE")

	env.FakeAI.SetModelsStatus(0)
	ok := env.Do(t, full, "GET", "/api/recruit/ai-models", nil)
	want(t, ok, 200)
	if strings.Contains(string(ok.Body), "fake-ai-key") {
		t.Errorf("the key is in the answer: %s", ok.Body)
	}
	for _, a := range env.FakeAI.ModelListAuth() {
		if a != "Bearer fake-ai-key" {
			t.Errorf("the gateway saw %q", a)
		}
	}
	// settings stay usable while the list is down: they do not depend on it
	env.FakeAI.SetModels(fakeai.ModelEntry{ID: "x"})
	want(t, putSetting(env, t, full, "ai_clean_model", "typed-by-hand"), 200)
}

package recruit

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
)

func modelInfos(ids ...string) []aiclient.ModelInfo {
	out := make([]aiclient.ModelInfo, len(ids))
	for i, id := range ids {
		out[i] = aiclient.ModelInfo{ID: id}
	}
	return out
}

func modelIDs(l *ModelList) []string {
	out := []string{}
	for _, m := range l.Models {
		out = append(out, m.ID)
	}
	return out
}

func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Only models that can chat are offered, sorted by id and without duplicates; what is not for chat is left out by
// the gateway's own endpoint types when it gives them, else by a conservative name rule.
func TestChatModelFilter(t *testing.T) {
	keep := []string{"deepseek-v4-flash", "deepseek-v4-flash-vision-exp", "claude-sonnet-5", "gpt-4o", "gpt-5-codex", "qwen3.6-plus", "kimi-k3", "gemini-3.5-flash", "glm-5.2", "MiniMax-M2.5", "grok-4.6", "gpt-6-astra"}
	drop := []string{"gpt-image-1", "gemini-3-pro-image", "gemini-2.5-flash-image", "MAI-Image-2.5", "wan2.6-i2v", "wan2.6-t2v", "happyhorse-1.0-r2v", "kling-v3", "kling-voice", "sora-2",
		"veo-3.1-generate-001", "MiniMax-Hailuo-02", "doubao-seedance-2-0-260128", "dola-seedream-5-0-pro-260628", "viduq3-mix", "vega-video-1.0-pro", "grok-imagine-video-1.5",
		"gpt-4o-mini-tts", "eleven_v3", "scribe_v2", "text-embedding-3-small", "whisper-1", "asr-x", "gpt-audio", "gpt-live-1", "kling-text-to-audio"}
	var in []aiclient.ModelInfo
	for _, id := range append(append([]string{}, keep...), drop...) {
		in = append(in, aiclient.ModelInfo{ID: id})
	}
	in = append(in, aiclient.ModelInfo{ID: "deepseek-v4-flash"}) // a duplicate
	got := chatModels(in)
	gotIDs := make([]string, len(got))
	for i, m := range got {
		gotIDs[i] = m.ID
	}
	if len(gotIDs) != len(keep) {
		t.Errorf("kept %v", gotIDs)
	}
	for i := 1; i < len(gotIDs); i++ {
		if gotIDs[i-1] >= gotIDs[i] {
			t.Errorf("not sorted / duplicate at %d: %v", i, gotIDs)
		}
	}
	set := map[string]bool{}
	for _, id := range gotIDs {
		set[id] = true
	}
	for _, id := range keep {
		if !set[id] {
			t.Errorf("%s was dropped", id)
		}
	}
	for _, id := range drop {
		if set[id] {
			t.Errorf("%s was kept", id)
		}
	}

	// the gateway's endpoint types decide when they are there
	typed := chatModels([]aiclient.ModelInfo{
		{ID: "plain-name-1", EndpointTypes: []string{"image-generation", "openai"}},
		{ID: "plain-name-2", EndpointTypes: []string{"openai-video"}},
		{ID: "plain-name-3", EndpointTypes: []string{"gemini-interactions"}},
		{ID: "plain-name-4", EndpointTypes: []string{"anthropic", "openai"}},
	})
	if len(typed) != 1 || typed[0].ID != "plain-name-4" {
		t.Errorf("typed: %+v", typed)
	}
}

func newCatalog(fetch func(context.Context) ([]aiclient.ModelInfo, error), clock *time.Time) *ModelCatalog {
	c := NewModelCatalog(fetch, "env-model", 5*time.Minute)
	c.now = func() time.Time { return *clock }
	return c
}

// The list is kept for the TTL, then fetched again; the default model is the environment's.
func TestModelCatalogCachesForTheTTL(t *testing.T) {
	var calls int32
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	c := newCatalog(func(context.Context) ([]aiclient.ModelInfo, error) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			return modelInfos("b", "a"), nil
		}
		return modelInfos("c"), nil
	}, &now)

	l, err := c.List(context.Background())
	if err != nil || !sameIDs(modelIDs(l), []string{"a", "b"}) || l.DefaultModel != "env-model" || !l.FetchedAt.Equal(now) {
		t.Fatalf("first: %+v %v", l, err)
	}
	now = now.Add(4 * time.Minute)
	if l, _ = c.List(context.Background()); calls != 1 || !sameIDs(modelIDs(l), []string{"a", "b"}) {
		t.Errorf("inside the TTL it is the cache: %d calls, %v", calls, modelIDs(l))
	}
	now = now.Add(2 * time.Minute)
	if l, _ = c.List(context.Background()); calls != 2 || !sameIDs(modelIDs(l), []string{"c"}) {
		t.Errorf("after the TTL it is fetched again: %d calls, %v", calls, modelIDs(l))
	}
}

// Many callers at once cost one request to the gateway.
func TestModelCatalogMergesConcurrentFetches(t *testing.T) {
	var calls int32
	release := make(chan struct{})
	now := time.Now()
	c := newCatalog(func(context.Context) ([]aiclient.ModelInfo, error) {
		atomic.AddInt32(&calls, 1)
		<-release
		return modelInfos("a"), nil
	}, &now)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l, err := c.List(context.Background()); err != nil || len(l.Models) != 1 {
				t.Errorf("list: %+v %v", l, err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond) // let them queue behind the one fetch (a wait here is only a delay, nothing asserts on it)
	close(release)
	wg.Wait()
	if n := atomic.LoadInt32(&calls); n != 1 {
		t.Errorf("%d gateway calls for 8 callers", n)
	}
}

// A failed fetch is an error (and is not cached), a not-configured client is its own error, and a list that is
// already there outlives a later failure.
func TestModelCatalogFailures(t *testing.T) {
	now := time.Now()
	fail := errors.New("gateway down")
	var err1 error = fail
	c := newCatalog(func(context.Context) ([]aiclient.ModelInfo, error) {
		if err1 != nil {
			return nil, err1
		}
		return modelInfos("a"), nil
	}, &now)
	if _, err := c.List(context.Background()); !errors.Is(err, ErrAIModelsUnavailable) {
		t.Errorf("a failure is ErrAIModelsUnavailable, got %v", err)
	}
	err1 = aiclient.ErrNotConfigured
	if _, err := c.List(context.Background()); !errors.Is(err, ErrAINotConfigured) {
		t.Errorf("no key is ErrAINotConfigured, got %v", err)
	}
	err1 = nil
	if l, err := c.List(context.Background()); err != nil || len(l.Models) != 1 {
		t.Fatalf("a failure is not cached: %+v %v", l, err)
	}
	now = now.Add(time.Hour)
	err1 = fail
	l, err := c.List(context.Background())
	if err != nil || len(l.Models) != 1 {
		t.Errorf("an expired list is served when the refresh fails: %+v %v", l, err)
	}
}

// One caller giving up does not fail the others that wait for the same fetch.
func TestModelCatalogCallerCancelDoesNotSpoilTheFetch(t *testing.T) {
	release := make(chan struct{})
	now := time.Now()
	c := newCatalog(func(ctx context.Context) ([]aiclient.ModelInfo, error) {
		<-release
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return modelInfos("a"), nil
	}, &now)
	ctx1, cancel1 := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := c.List(ctx1); done <- err }()
	time.Sleep(30 * time.Millisecond)
	cancel1()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("the canceled caller gets its own cancel, got %v", err)
	}
	close(release)
	if l, err := c.List(context.Background()); err != nil || len(l.Models) != 1 {
		t.Errorf("the next caller: %+v %v", l, err)
	}
}

package recruit

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
)

// The model list of the AI settings page: what the gateway behind AI_BASE_URL offers, read with the server's own
// key (the key never leaves the backend) and kept in the process for a few minutes, so that the settings page does
// not ask the gateway every time it opens.

var (
	// ErrAIModelsUnavailable: the gateway did not give a model list (down, timed out, refused the key, nonsense).
	// RECRUIT_AI_MODELS_UNAVAILABLE; the gateway's own text is never passed on.
	ErrAIModelsUnavailable = errors.New("暂时无法获取模型列表，仍可手动输入模型名称")
	// ErrAINotConfigured: no AI key is set, there is nothing to ask. RECRUIT_AI_NOT_CONFIGURED.
	ErrAINotConfigured = errors.New("未配置 AI 服务")
)

// ModelOption is one model of the list.
type ModelOption struct {
	ID string `json:"id"`
}

// ModelList is the answer of GET /api/recruit/ai-models. DefaultModel is what an empty model setting falls back to
// (AI_MODEL, not a secret), FetchedAt when the gateway was asked.
type ModelList struct {
	Models       []ModelOption `json:"models"`
	DefaultModel string        `json:"default_model"`
	FetchedAt    time.Time     `json:"fetched_at"`
}

// ModelCacheTTL is how long a fetched list is kept.
const ModelCacheTTL = 5 * time.Minute

// modelFetchTimeout bounds one request to the gateway however many callers wait for it.
const modelFetchTimeout = 15 * time.Second

// ModelCatalog fetches the gateway's model list and keeps it for a while; callers at the same moment share one
// request.
type ModelCatalog struct {
	fetch        func(ctx context.Context) ([]aiclient.ModelInfo, error)
	defaultModel string
	ttl          time.Duration
	now          func() time.Time

	mu       sync.Mutex
	cached   *ModelList
	inflight *modelFetch
}

type modelFetch struct {
	done chan struct{}
	list *ModelList
	err  error
}

// NewModelCatalog creates the catalog; fetch is (*aiclient.Client).ListModels, defaultModel is AI_MODEL.
func NewModelCatalog(fetch func(ctx context.Context) ([]aiclient.ModelInfo, error), defaultModel string, ttl time.Duration) *ModelCatalog {
	return &ModelCatalog{fetch: fetch, defaultModel: defaultModel, ttl: ttl, now: time.Now}
}

// List gives the cached list, or fetches it. A failed fetch is not cached; when an older list is at hand it is
// served instead of the failure.
func (m *ModelCatalog) List(ctx context.Context) (*ModelList, error) {
	m.mu.Lock()
	if m.cached != nil && m.now().Sub(m.cached.FetchedAt) < m.ttl {
		l := m.cached
		m.mu.Unlock()
		return l, nil
	}
	f := m.inflight
	if f == nil {
		f = &modelFetch{done: make(chan struct{})}
		m.inflight = f
		// the fetch belongs to everyone waiting for it, so one caller going away does not cancel it
		go m.run(context.WithoutCancel(ctx), f)
	}
	m.mu.Unlock()

	select {
	case <-f.done:
		return f.list, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Reset forgets the cached list (for tests; a fetch already under way still finishes).
func (m *ModelCatalog) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cached = nil
}

func (m *ModelCatalog) run(ctx context.Context, f *modelFetch) {
	ctx, cancel := context.WithTimeout(ctx, modelFetchTimeout)
	defer cancel()
	infos, err := m.fetch(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case err == nil:
		f.list = &ModelList{Models: chatModels(infos), DefaultModel: m.defaultModel, FetchedAt: m.now()}
		m.cached = f.list
	case errors.Is(err, aiclient.ErrNotConfigured):
		f.err = ErrAINotConfigured
	case m.cached != nil:
		f.list = m.cached
	default:
		f.err = ErrAIModelsUnavailable
	}
	m.inflight = nil
	close(f.done)
}

// notChatName catches the names of models that are plainly not for chat (pictures, video, speech, embeddings),
// for gateways that do not say what a model is for. It is deliberately conservative: a model that slips through is
// still just a name the administrator can pick, one wrongly hidden can still be typed in.
var notChatName = regexp.MustCompile(`(?i)(image|video|i2v|t2v|r2v|tts|asr|embedding|whisper|eleven_|scribe|audio|voice|seedream|seedance|kling|veo-|sora|hailuo|viduq|-live-|imagine|nano-banana|^wan\d)`)

// notChatEndpoint are the endpoint types a gateway gives to models that cannot chat.
var notChatEndpoint = map[string]bool{"image-generation": true, "openai-video": true, "gpt-live": true}

// isChatModel says whether a model is offered. A gateway that lists endpoint types is believed: a model without
// the chat ("openai") endpoint, or with a picture / video / live one, is out; otherwise the name decides.
func isChatModel(m aiclient.ModelInfo) bool {
	if len(m.EndpointTypes) > 0 {
		chat := false
		for _, t := range m.EndpointTypes {
			if notChatEndpoint[t] {
				return false
			}
			chat = chat || t == "openai"
		}
		if !chat {
			return false
		}
	}
	return !notChatName.MatchString(m.ID)
}

// chatModels keeps the chat models, once each, sorted by id.
func chatModels(in []aiclient.ModelInfo) []ModelOption {
	seen := map[string]bool{}
	out := []ModelOption{}
	for _, m := range in {
		if seen[m.ID] || !isChatModel(m) {
			continue
		}
		seen[m.ID] = true
		out = append(out, ModelOption{ID: m.ID})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

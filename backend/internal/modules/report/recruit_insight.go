package report

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
	"github.com/dgt-saas/backend/internal/modules/recruit"
)

// InsightAI is what the insight needs of the generation client.
type InsightAI interface {
	Configured() bool
	CompleteStream(ctx context.Context, tag string, opts aiclient.CallOptions, system, user string, onChunk func(chunk string)) (aiclient.Result, error)
}

// The AI insight of the weekly and monthly report: one paragraph and three suggestions about the period, written by the
// generation client (not TypeSafe: it returns judgements, not prose; see .claude/rules/ai.md) from facts the code
// has already worked out. Versions are kept, the same data is not generated twice, and nothing the model fails to
// deliver is ever saved.

type insightService struct {
	rr *RecruitReports
	// how a request that finds the period leased waits for the other's result
	waitPoll, waitTimeout time.Duration
	waiting               atomic.Int32 // requests waiting on a lease right now (the tests wait for them)
	afterPlan             func()       // called between the lookup of the current version and taking the lease (tests only)
}

func newInsightService(rr *RecruitReports) *insightService {
	return &insightService{rr: rr, waitPoll: 200 * time.Millisecond, waitTimeout: 20 * time.Second}
}

// SetInsightAI replaces the generation client and returns the one it replaced (the tests use it to run the insight
// with no API key set).
func (h *Handler) SetInsightAI(ai InsightAI) InsightAI {
	prev := h.rr.deps.AI
	h.rr.deps.AI = ai
	return prev
}

// SetInsightWait changes how a request that finds the period leased polls for the other's result (the tests use it so
// that giving up takes milliseconds, not twenty seconds).
func (h *Handler) SetInsightWait(poll, timeout time.Duration) {
	h.rr.ins.waitPoll, h.rr.ins.waitTimeout = poll, timeout
}

// SetInsightHook installs a function called, for every insight that has to be generated, between the lookup of the
// current version and the taking of the lease: the moment in which another request can finish (the tests use it to
// make that happen). nil removes it.
func (h *Handler) SetInsightHook(afterPlan func()) { h.rr.ins.afterPlan = afterPlan }

// InsightWaiters is the number of insight requests waiting for another request's version at this moment.
func (h *Handler) InsightWaiters() int { return int(h.rr.ins.waiting.Load()) }

// insightPlan is everything decided before a stream is opened: the context and its fingerprint, the settings in
// force, the version that is current, and whether it can be reused.
type insightPlan struct {
	win      insightWindow
	lang     string
	key      insightKey
	data     *insightContext
	snapshot []byte
	ctxHash  string
	cfgHash  string
	cfg      recruit.ReportAIConfig
	current  *insightVersion
	reuse    bool
	force    bool
}

// plan works out the context and the configuration, finds the current version and decides whether it stands. A forced
// regeneration right after a version was made is refused (every click is a model call and a version).
func (s *insightService) plan(ctx context.Context, w insightWindow, lang string, force bool) (*insightPlan, error) {
	data, err := s.rr.buildInsightContext(ctx, w)
	if err != nil {
		return nil, err
	}
	cfg, err := s.rr.deps.Settings.ReportConfig(ctx)
	if err != nil {
		return nil, err
	}
	p := &insightPlan{win: w, lang: lang, key: w.key(lang), data: data, snapshot: data.snapshot(), ctxHash: data.hash(), cfg: cfg, force: force}
	p.cfgHash = insightConfig{Model: cfg.EffectiveModel(), Prompt: cfg.Prompt, Temperature: cfg.Temperature, MaxTokens: cfg.MaxTokens,
		HasAPIKey: s.rr.deps.AI.Configured(), Schema: insightSchemaVersion}.hash()
	if p.current, err = s.rr.repo.currentInsight(ctx, p.key); err != nil {
		return nil, err
	}
	if p.current != nil {
		if force && s.rr.now().Sub(p.current.GeneratedAt) < insightCooldown {
			return nil, ErrInsightCooldown
		}
		p.reuse = !force && p.current.ContextHash == p.ctxHash && p.current.ConfigHash == p.cfgHash
	}
	return p, nil
}

// source is the stable word for where a version came from.
func sourceOf(v *insightVersion) string {
	if v.SourceKind == "local_fallback" {
		return "local_fallback"
	}
	return "ai"
}

// The events of the stream. They carry codes and numbers, never prose: the screen words them.
type insightEmit func(event map[string]any)

func doneEvent(v *insightVersion, source string, cacheHit bool) map[string]any {
	ev := map[string]any{"stage": "done", "used_ai": false, "cache_hit": cacheHit, "source": source, "version": nil, "generated_at": nil, "numbers_unverified": []string{}}
	if v != nil {
		ev["used_ai"], ev["version"], ev["generated_at"] = v.UsedAI, v.Version, v.GeneratedAt.Format(time.RFC3339)
		ev["numbers_unverified"] = unverifiedNumbers(v.Summary, v.Snapshot)
	}
	return ev
}

func errorEvent(err *errCode, fatal bool) map[string]any {
	return map[string]any{"stage": "error", "code": err.code, "fatal": fatal}
}

type errCode struct{ code string }

var (
	codeBusy       = &errCode{ErrInsightBusy.Code}
	codeSaveFailed = &errCode{ErrInsightSaveFailed.Code}
	codeAIFailed   = &errCode{ErrInsightAIFailed.Code}
	codeAIEmpty    = &errCode{ErrInsightAIEmpty.Code}
)

// stream runs the insight for a plan and reports to emit; ctx ends when the client goes away. Nothing in it fails
// the request any more (the status was sent with the first event): a problem is an "error" event with a code. An
// error with fatal=false is a degradation: the text shown so far is replaced by the local summary that follows.
func (s *insightService) stream(ctx context.Context, p *insightPlan, actor string, emit insightEmit) {
	emit(map[string]any{"stage": "open", "period": p.win.Period, "lang": p.lang, "start": p.win.Start.Format(dateFmt), "end": p.win.End.Format(dateFmt)})
	emit(map[string]any{"stage": "init"})
	reuse := func(v *insightVersion) {
		emit(map[string]any{"stage": "delta", "text": v.Summary})
		emit(doneEvent(v, "cache", true))
	}
	if p.reuse {
		reuse(p.current)
		return
	}

	baseline := 0
	if p.current != nil {
		baseline = p.current.Version
	}
	reason := "miss"
	switch {
	case p.force:
		reason = "force"
	case p.current != nil:
		reason = "context_changed"
	}
	repo := s.rr.repo
	if s.afterPlan != nil {
		s.afterPlan()
	}
	token, err := repo.acquireLease(ctx, p.key, reason)
	if err != nil {
		s.rr.deps.Log.Error("insight lease", zap.Error(err))
		emit(errorEvent(codeSaveFailed, true))
		return
	}
	if token == "" { // somebody else is generating this period: wait for what they make
		if v := s.waitForVersion(ctx, p, baseline); v != nil {
			reuse(v)
			return
		}
		if ctx.Err() == nil {
			emit(errorEvent(codeBusy, true))
		}
		return
	}
	defer func() { // whatever happened, and whether the client is still there
		if err := repo.releaseLease(ctx, p.key, token); err != nil {
			s.rr.deps.Log.Warn("release insight lease", zap.Error(err))
		}
	}()
	// Another request may have finished between the lookup of the current version and taking the lease: look again,
	// now that nobody else can be writing. Without this the second of two requests would generate the period again.
	if cur, err := repo.currentInsight(ctx, p.key); err == nil && cur != nil {
		if p.force && cur.Version > baseline || !p.force && cur.ContextHash == p.ctxHash && cur.ConfigHash == p.cfgHash {
			reuse(cur)
			return
		}
	}

	save := func(summary string, usedAI bool) *insightVersion {
		n := newInsightVersion{Summary: summary, UsedAI: usedAI, SourceKind: "local_fallback", Snapshot: p.snapshot, ContextHash: p.ctxHash, ConfigHash: p.cfgHash, By: actor}
		if usedAI {
			n.SourceKind, n.ModelName = "ai", p.cfg.EffectiveModel()
		}
		v, err := repo.saveInsight(ctx, p.key, token, n)
		if err != nil {
			if !errors.Is(err, ErrLeaseLost) {
				s.rr.deps.Log.Error("save insight", zap.Error(err))
			}
			return nil
		}
		return v
	}
	fallback := fallbackSummary(p.data, p.lang)

	// no API key: the summary the code writes is the insight, kept as a version of its own kind
	if !s.rr.deps.AI.Configured() {
		emit(map[string]any{"stage": "calling", "model": ""})
		v := save(fallback, false)
		if v == nil {
			emit(errorEvent(codeSaveFailed, true))
			return
		}
		emit(map[string]any{"stage": "delta", "text": fallback})
		emit(doneEvent(v, "local_fallback", false))
		return
	}

	emit(map[string]any{"stage": "calling", "model": p.cfg.EffectiveModel()})
	res, err := s.rr.deps.AI.CompleteStream(ctx, "recruit_report_insight",
		aiclient.CallOptions{Model: p.cfg.Model, Temperature: aiclient.Temp(p.cfg.Temperature), MaxTokens: p.cfg.MaxTokens},
		languageInstruction(p.cfg.Prompt, p.lang), insightUserMessage(p.data),
		func(chunk string) { emit(map[string]any{"stage": "delta", "text": chunk}) })
	if ctx.Err() != nil || errors.Is(err, aiclient.ErrCanceled) || errors.Is(err, context.Canceled) {
		return // the client left: nothing to save, the lease goes back
	}
	text := strings.TrimSpace(res.Content)
	switch {
	case err != nil: // the reason goes to the log, never to the client
		s.rr.deps.Log.Warn("insight generation failed", zap.Error(err))
		s.degrade(emit, codeAIFailed, fallback)
		return
	case text == "":
		s.degrade(emit, codeAIEmpty, fallback)
		return
	case res.Truncated():
		s.degrade(emit, codeAIEmpty, fallback)
		return
	}
	v := save(text, true)
	if v == nil {
		emit(errorEvent(codeSaveFailed, true))
		return
	}
	emit(doneEvent(v, "generated", false))
}

// degrade says what went wrong and shows the local summary instead; nothing is saved, so the next request tries again.
func (s *insightService) degrade(emit insightEmit, code *errCode, fallback string) {
	emit(errorEvent(code, false))
	emit(map[string]any{"stage": "delta", "text": fallback})
	emit(doneEvent(nil, "local_fallback", false))
}

// waitForVersion polls for the result of the request that holds the lease: for a normal request a current version
// made from this same data and settings, for a forced one a version newer than the one there was. It gives up after the
// timeout (nil) and never calls the model itself.
func (s *insightService) waitForVersion(ctx context.Context, p *insightPlan, baseline int) *insightVersion {
	s.waiting.Add(1)
	defer s.waiting.Add(-1)
	deadline := time.NewTimer(s.waitTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(s.waitPoll)
	defer tick.Stop()
	for {
		v, err := s.rr.repo.currentInsight(ctx, p.key)
		if err == nil && v != nil {
			if p.force {
				if v.Version > baseline {
					return v
				}
			} else if v.ContextHash == p.ctxHash && v.ConfigHash == p.cfgHash {
				return v
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-deadline.C:
			return nil
		case <-tick.C:
		}
	}
}

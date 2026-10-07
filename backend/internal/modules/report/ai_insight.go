package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const insightSystemPrompt = `你是一位资深的招聘运营顾问。基于提供的招聘漏斗数据（按岗位维度），给出一段 180-220 字的洞察总结，
结构必须是：
1. 一句话点出当前整体招聘的核心进展或主要瓶颈；
2. 用具体数字解释问题原因（哪个岗位的漏斗卡在哪一环转化率最低、招聘编制缺口最大等）；
3. 给出 3 条可执行的优化建议，**必须用 "1. ", "2. ", "3. " 编号**且每条 ≤30 字。

输出为纯文本，不要 Markdown，不要 JSON。`

// FunnelInsightInput is one job's funnel row.
type FunnelInsightInput struct {
	JobTitle       string
	Department     string
	Status         string
	Headcount      int
	Filled         int
	New            int
	Screening      int
	Interview      int
	Offered        int
	Hired          int
	Rejected       int
	ConversionRate float64
}

// InsightEvent is one SSE payload.
type InsightEvent struct {
	Stage  string `json:"stage"` // delta | done | error | calling
	Text   string `json:"text,omitempty"`
	UsedAI *bool  `json:"used_ai,omitempty"`
}

type chatStreamer interface {
	Configured() bool
	ChatStream(ctx context.Context, tag, systemPrompt, userPrompt string, temperature float64, onChunk func(chunk string)) error
}

type InsightService struct {
	ai         chatStreamer
	chunkDelay time.Duration
}

// NewInsightService accepts *aiclient.Client (or any chatStreamer). ai may be nil.
func NewInsightService(ai chatStreamer) *InsightService {
	return &InsightService{ai: ai, chunkDelay: 25 * time.Millisecond}
}

type insightJob struct {
	JobTitle            string  `json:"job_title"`
	Department          *string `json:"department"`
	Status              string  `json:"status"`
	Headcount           int     `json:"headcount"`
	FilledCount         int     `json:"filled_count"`
	CandidatesNew       int     `json:"candidates_new"`
	CandidatesScreening int     `json:"candidates_screening"`
	CandidatesInterview int     `json:"candidates_interview"`
	CandidatesOffered   int     `json:"candidates_offered"`
	CandidatesHired     int     `json:"candidates_hired"`
	CandidatesRejected  int     `json:"candidates_rejected"`
	ConversionRatePct   float64 `json:"conversion_rate_pct"`
}

type insightContext struct {
	TotalJobs      int          `json:"total_jobs"`
	TotalHeadcount int          `json:"total_headcount"`
	TotalFilled    int          `json:"total_filled"`
	TotalNewResume int          `json:"total_new_resumes"`
	TotalHired     int          `json:"total_hired"`
	Jobs           []insightJob `json:"jobs"`
}

func buildInsightContext(items []FunnelInsightInput) insightContext {
	c := insightContext{TotalJobs: len(items), Jobs: make([]insightJob, 0, len(items))}
	for _, r := range items {
		c.TotalHeadcount += r.Headcount
		c.TotalFilled += r.Filled
		c.TotalNewResume += r.New
		c.TotalHired += r.Hired
		var dept *string
		if r.Department != "" {
			d := r.Department
			dept = &d
		}
		c.Jobs = append(c.Jobs, insightJob{r.JobTitle, dept, r.Status, r.Headcount, r.Filled, r.New, r.Screening,
			r.Interview, r.Offered, r.Hired, r.Rejected, r.ConversionRate})
	}
	return c
}

func buildInsightUserPrompt(c insightContext) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return "", err
	}
	return "以下是当前招聘漏斗数据（JSON）：\n" + string(bytes.TrimRight(buf.Bytes(), "\n")), nil
}

func fallbackInsightSummary(c insightContext) string {
	return fmt.Sprintf("当前共有 %d 个招聘岗位，编制 %d 人，已入职 %d 人，累计入库简历 %d 份。"+
		"由于未配置 AI_API_KEY，此处为本地兜底摘要：请关注转化率最低的岗位，排查是筛选标准还是面试环节的问题。"+
		"1. 优先跟进高转化率岗位的候选人。2. 复盘低转化率岗位的JD与筛选标准。3. 加快offer发放节奏。",
		c.TotalJobs, c.TotalHeadcount, c.TotalFilled, c.TotalNewResume)
}

func (s *InsightService) streamText(ctx context.Context, text string, emit func(InsightEvent)) error {
	rs := []rune(text)
	for i := 0; i < len(rs); i += 4 {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := i + 4
		if end > len(rs) {
			end = len(rs)
		}
		emit(InsightEvent{Stage: "delta", Text: string(rs[i:end])})
		if s.chunkDelay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.chunkDelay):
			}
		}
	}
	return nil
}

func (s *InsightService) fallback(ctx context.Context, c insightContext, emit func(InsightEvent)) error {
	if err := s.streamText(ctx, fallbackInsightSummary(c), emit); err != nil {
		return err
	}
	f := false
	emit(InsightEvent{Stage: "done", UsedAI: &f})
	return nil
}

// StreamFunnelSummary streams an AI narrative over the funnel data via emit.
// status is accepted for parity with the HTTP query (filtering is done by the
// caller). Returns ctx.Err() if the context is cancelled mid-stream.
func (s *InsightService) StreamFunnelSummary(ctx context.Context, items []FunnelInsightInput, status string, emit func(InsightEvent)) error {
	_ = status
	c := buildInsightContext(items)

	if s.ai == nil || !s.ai.Configured() {
		emit(InsightEvent{Stage: "calling", Text: "未配置 AI_API_KEY，使用本地兜底摘要"})
		return s.fallback(ctx, c, emit)
	}
	user, err := buildInsightUserPrompt(c)
	if err != nil {
		return err
	}

	got := false
	err = s.ai.ChatStream(ctx, "funnel_insight", insightSystemPrompt, user, 0.4, func(chunk string) {
		if ctx.Err() != nil || chunk == "" {
			return
		}
		got = true
		emit(InsightEvent{Stage: "delta", Text: chunk})
	})
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		emit(InsightEvent{Stage: "error", Text: fmt.Sprintf("调用异常：%v", err)})
		if got {
			f := false
			emit(InsightEvent{Stage: "done", UsedAI: &f})
			return nil
		}
		return s.fallback(ctx, c, emit)
	}
	if !got {
		emit(InsightEvent{Stage: "error", Text: "模型未返回有效内容，使用本地兜底"})
		return s.fallback(ctx, c, emit)
	}
	t := true
	emit(InsightEvent{Stage: "done", UsedAI: &t})
	return nil
}

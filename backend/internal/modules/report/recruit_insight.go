package report

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/infra/aiclient"
)

// InsightAI is what the insight needs of the generation client.
type InsightAI interface {
	Configured() bool
	CompleteStream(ctx context.Context, tag string, opts aiclient.CallOptions, system, user string, onChunk func(chunk string)) (aiclient.Result, error)
}

type insightService struct{ rr *RecruitReports }

func newInsightService(rr *RecruitReports) *insightService { return &insightService{rr: rr} }

func (h *Handler) RecruitInsightHistory(c *gin.Context) {}
func (h *Handler) RecruitInsightStream(c *gin.Context)  {}
func (h *Handler) RecruitExport(c *gin.Context)         {}

const (
	exportHRPerformance    = "hr_performance"
	exportFunnelCandidates = "funnel_candidates"
)

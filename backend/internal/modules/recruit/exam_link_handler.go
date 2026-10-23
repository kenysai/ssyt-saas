package recruit

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/datascope"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const examSubmitThanks = "已交卷，感谢作答！"

// registerExamLinkRoutes registers the routes the candidate uses without signing in, under /api/exam-link/:token. The
// token in the path is the authorisation. All of them carry publicPageHeaders and a limit per client address; the
// limit per link and the one on links that do not exist are applied in the handler. These routes never answer 401 or
// 403: the frontend's client would refresh the sign-in and leave for the login page.
func (h *Handler) registerExamLinkRoutes(api *gin.RouterGroup, rc *redis.Client) {
	if h.exam == nil {
		return
	}
	p := &publicExam{ex: h.exam, guard: &redisExamGuard{rc: rc}, misses: &redisExamFailures{rc: rc}}
	g := api.Group("/exam-link", publicPageHeaders)
	g.GET("/:token", middleware.RateLimitByIP(rc, "exam-view", examViewPerIP, time.Minute), p.View)
	g.POST("/:token/start", middleware.RateLimitByIP(rc, "exam-start", examStartPerIP, time.Minute), p.Start)
	g.PUT("/:token/answers", middleware.RateLimitByIP(rc, "exam-save", examSavePerIP, time.Minute), p.Save)
	g.POST("/:token/submit", middleware.RateLimitByIP(rc, "exam-submit", examSubmitPerIP, time.Minute), p.Submit)
}

// publicExam is the handler of the public exam link. Every query it makes sees every candidate (AllAccess): the
// candidate was entered by some HR, and the person with the link is not one of their users.
type publicExam struct {
	ex     *Exam
	guard  ExamLinkGuard
	misses *redisExamFailures
}

func (p *publicExam) context(c *gin.Context) context.Context {
	return datascope.AllAccess(c.Request.Context())
}

// fail answers an error of the link. A link that does not exist is counted; once the address has asked for too many,
// it is refused with 429. The check comes after the lookup, so a valid link is never refused because of the guesses of
// someone else behind the same address.
func (p *publicExam) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errExamRateLimited):
		response.Error(c, apperrors.TooManyRequests)
		return
	case errors.Is(err, ErrExamLinkInvalid):
		if p.misses.Blocked(c.Request.Context(), c.ClientIP()) {
			response.Error(c, apperrors.TooManyRequests)
			return
		}
		p.misses.Fail(c.Request.Context(), c.ClientIP())
	}
	fail(c, err)
}

// body reads a JSON body of at most limit bytes into v. An empty body is allowed when optional.
func (p *publicExam) body(c *gin.Context, limit int64, v any, optional bool) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	if err := c.ShouldBindJSON(v); err != nil {
		var over *http.MaxBytesError
		switch {
		case errors.As(err, &over):
			fail(c, ErrExamBodyTooLarge)
		case optional && errors.Is(err, io.EOF):
			return true
		default:
			response.BindError(c, err)
		}
		return false
	}
	return true
}

// View handles GET /api/exam-link/:token.
func (p *publicExam) View(c *gin.Context) {
	out, err := p.ex.LinkView(p.context(c), c.Param("token"), p.guard)
	if err != nil {
		p.fail(c, err)
		return
	}
	response.OK(c, out)
}

// Start handles POST /api/exam-link/:token/start.
func (p *publicExam) Start(c *gin.Context) {
	var ignored struct{}
	if !p.body(c, examSmallBodyLimit, &ignored, true) {
		return
	}
	id, started, out, err := p.ex.LinkStart(p.context(c), c.Param("token"), p.guard)
	if err != nil {
		p.fail(c, err)
		return
	}
	if started { // a repeated start is no event: the rule records a success only when it is annotated
		audit.Detail(c, "exam_id", id) // which exam, never who the candidate is
	}
	response.OK(c, out)
}

// Save handles PUT /api/exam-link/:token/answers (an autosave: not an event of the audit trail).
func (p *publicExam) Save(c *gin.Context) {
	var req ExamSaveRequest
	if !p.body(c, examLinkBodyLimit, &req, false) {
		return
	}
	out, err := p.ex.LinkSave(p.context(c), c.Param("token"), &req, p.guard)
	if err != nil {
		p.fail(c, err)
		return
	}
	response.OK(c, out)
}

// Submit handles POST /api/exam-link/:token/submit.
func (p *publicExam) Submit(c *gin.Context) {
	var req ExamSubmitRequest
	if !p.body(c, examLinkBodyLimit, &req, false) {
		return
	}
	id, err := p.ex.LinkSubmit(p.context(c), c.Param("token"), &req, p.guard)
	if err != nil {
		p.fail(c, err)
		return
	}
	audit.Detail(c, "exam_id", id) // never the answers
	response.OK(c, gin.H{"ok": true, "message": examSubmitThanks})
}

package exam

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers HR-facing (authenticated) endpoints, gated by
// hr:view (reads) and hr:edit (writes).
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	view := rbacMiddleware.RequireDBPermission("hr:view")
	edit := rbacMiddleware.RequireDBPermission("hr:edit")

	candidateExams := r.Group("/candidates/:id/exams")
	{
		candidateExams.GET("", view, h.ListExams)
		candidateExams.POST("/generate", edit, h.GenerateExam)
	}

	exams := r.Group("/exams")
	{
		exams.POST("/:examId/send", edit, h.SendExam)
		exams.POST("/:examId/grade", edit, h.GradeExam)
		exams.DELETE("/:examId", edit, h.DeleteExam)
	}
}

// RegisterPublicRoutes registers the candidate-facing (unauthenticated,
// token-based) exam-taking endpoints, rate limited same as rims-bodao's
// exams.py (_RATE_GET_MAX=30, _RATE_POST_MAX=10 per minute).
func (h *Handler) RegisterPublicRoutes(r *gin.RouterGroup, redisClient *redis.Client) {
	examGet := r.Group("/exam")
	examGet.Use(middleware.RateLimitByIP(redisClient, "exam-get", 30, time.Minute))
	examGet.GET("/:token", h.GetPublicExam)

	examPost := r.Group("/exam")
	examPost.Use(middleware.RateLimitByIP(redisClient, "exam-post", 10, time.Minute))
	examPost.POST("/:token", h.SubmitExam)
}

func (h *Handler) ListExams(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	exams, err := h.service.ListExamsByCandidate(c.Request.Context(), candidateID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, exams)
}

// GenerateExam streams AI exam generation via SSE. Event payloads carry a
// "stage" field (open/delta/done/saved/error), matching rims-bodao's wire
// shape so a frontend port of its SSE parser needs minimal changes.
func (h *Handler) GenerateExam(c *gin.Context) {
	candidateID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid candidate id")
		return
	}

	var req GenerateExamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.Difficulty == "" {
		req.Difficulty = DifficultyIntermediate
	}

	createdBy := getUserIDFromContext(c)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	c.SSEvent("message", gin.H{"stage": "open", "candidate_id": candidateID})
	c.Writer.Flush()

	examID, qs, err := h.service.GenerateExamStream(c.Request.Context(), candidateID, &req, createdBy, func(text string) {
		c.SSEvent("message", gin.H{"stage": "delta", "text": text})
		c.Writer.Flush()
	})
	if err != nil {
		c.SSEvent("message", gin.H{"stage": "error", "msg": err.Error()})
		c.Writer.Flush()
		return
	}

	c.SSEvent("message", gin.H{
		"stage":          "saved",
		"exam_id":        examID,
		"question_count": len(qs.Questions),
		"total_score":    qs.TotalScore,
		"msg":            "题目已生成，可发送给候选人",
	})
	c.Writer.Flush()
}

func (h *Handler) SendExam(c *gin.Context) {
	examID, err := strconv.Atoi(c.Param("examId"))
	if err != nil {
		response.BadRequest(c, "invalid exam id")
		return
	}

	token, expiry, err := h.service.SendExam(c.Request.Context(), examID)
	if err != nil {
		switch {
		case errors.Is(err, ErrExamNotFound):
			response.NotFound(c, err.Error())
		case errors.Is(err, ErrExamAlreadySubmitted):
			response.Conflict(c, err.Error())
		default:
			response.Error(c, err)
		}
		return
	}

	response.OK(c, gin.H{
		"token":      token,
		"link":       "/exam/" + token,
		"expires_at": expiry,
	})
}

// GradeExam streams AI exam grading via SSE, same event shape as GenerateExam.
func (h *Handler) GradeExam(c *gin.Context) {
	examID, err := strconv.Atoi(c.Param("examId"))
	if err != nil {
		response.BadRequest(c, "invalid exam id")
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	c.SSEvent("message", gin.H{"stage": "open", "exam_id": examID})
	c.Writer.Flush()

	result, err := h.service.GradeExamStream(c.Request.Context(), examID, func(text string) {
		c.SSEvent("message", gin.H{"stage": "delta", "text": text})
		c.Writer.Flush()
	})
	if err != nil {
		c.SSEvent("message", gin.H{"stage": "error", "msg": err.Error()})
		c.Writer.Flush()
		return
	}

	c.SSEvent("message", gin.H{
		"stage":          "saved",
		"exam_id":        examID,
		"total_score":    result.TotalScore,
		"recommendation": result.Recommendation,
		"msg":            "判卷结果已写入",
	})
	c.Writer.Flush()
}

func (h *Handler) DeleteExam(c *gin.Context) {
	examID, err := strconv.Atoi(c.Param("examId"))
	if err != nil {
		response.BadRequest(c, "invalid exam id")
		return
	}

	if err := h.service.DeleteExam(c.Request.Context(), examID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) GetPublicExam(c *gin.Context) {
	view, err := h.service.GetPublicExamView(c.Request.Context(), c.Param("token"))
	if err != nil {
		respondExamError(c, err)
		return
	}
	response.OK(c, view)
}

func (h *Handler) SubmitExam(c *gin.Context) {
	var req SubmitExamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.service.SubmitExam(c.Request.Context(), c.Param("token"), &req); err != nil {
		respondExamError(c, err)
		return
	}
	response.OK(c, gin.H{"ok": true, "message": "已交卷，感谢作答！"})
}

func respondExamError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrExamNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrExamTokenExpired):
		c.JSON(http.StatusGone, response.Response{
			Success: false,
			Error:   &response.ErrorInfo{Code: "EXAM_LINK_EXPIRED", Message: err.Error()},
		})
	case errors.Is(err, ErrExamAlreadySubmitted):
		response.Conflict(c, err.Error())
	case errors.Is(err, ErrExamNotSubmittable), errors.Is(err, ErrExamNotGradable), errors.Is(err, ErrExamNoAnswerableContext):
		response.BadRequest(c, err.Error())
	case errors.Is(err, ErrExamAIRequired):
		response.Error(c, apperrors.New(apperrors.ErrInternal, err.Error()))
	default:
		response.Error(c, err)
	}
}

func getUserIDFromContext(c *gin.Context) int {
	if employeeID, exists := c.Get("employee_id"); exists {
		if id, ok := employeeID.(int); ok && id > 0 {
			return id
		}
	}
	if userID, exists := c.Get("user_id"); exists {
		if id, ok := userID.(int); ok {
			return id
		}
	}
	return 0
}

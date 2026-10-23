package recruit

import (
	"errors"
	"io"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// WithExam adds the written exam to the handler. Without it its routes are not registered.
func (h *Handler) WithExam(x *Exam) *Handler {
	h.exam = x
	return h
}

// registerExamRoutes adds HR's exam routes next to the others; they carry the recruitment scope like every candidate
// route, so an exam is as visible as its candidate.
func (h *Handler) registerExamRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	if h.exam == nil {
		return
	}
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	scope := rbac.InjectRecruitScope()

	cands := r.Group("/candidates", scope)
	{
		cands.GET("/:id/exams", view, h.ListExams)
		cands.POST("/:id/exams/generate", edit, h.GenerateExam)
		cands.POST("/:id/exams/:eid/send", edit, h.SendExam)
		cands.POST("/:id/exams/:eid/grade", edit, h.GradeExam)
		cands.PUT("/:id/exams/:eid/review", edit, h.ReviewExam)
		cands.DELETE("/:id/exams/:eid", edit, h.DeleteExam)
		cands.POST("/:id/interview-questions", edit, h.AddInterviewQuestion)
		cands.DELETE("/:id/interview-questions/:idx", edit, h.RemoveInterviewQuestion)
	}
}

// ListExams handles GET /api/candidates/:id/exams.
func (h *Handler) ListExams(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	out, err := h.exam.List(c.Request.Context(), id, auth.IsAdmin(c))
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// GenerateExam handles POST /api/candidates/:id/exams/generate (an event stream).
func (h *Handler) GenerateExam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req GenerateExamRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) { // no body = every default
		response.BindError(c, err)
		return
	}
	plan, err := h.exam.PrepareGenerate(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.exam.RunGenerate(s.Context(), plan, emit)
}

// SendExam handles POST /api/candidates/:id/exams/:eid/send.
func (h *Handler) SendExam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	eid, ok := pathID(c, "eid")
	if !ok {
		return
	}
	var req SendExamRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.BindError(c, err)
		return
	}
	out, err := h.exam.Send(c.Request.Context(), actor(c), id, eid, req.Force)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// GradeExam handles POST /api/candidates/:id/exams/:eid/grade (an event stream).
func (h *Handler) GradeExam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	eid, ok := pathID(c, "eid")
	if !ok {
		return
	}
	plan, err := h.exam.PrepareGrade(c.Request.Context(), actor(c), id, eid)
	if err != nil {
		fail(c, err)
		return
	}
	s, emit := openStream(c)
	defer s.Close()
	h.exam.RunGrade(s.Context(), plan, emit)
}

// ReviewExam handles PUT /api/candidates/:id/exams/:eid/review.
func (h *Handler) ReviewExam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	eid, ok := pathID(c, "eid")
	if !ok {
		return
	}
	var req ReviewExamRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.exam.Review(c.Request.Context(), actor(c), id, eid, &req, auth.IsAdmin(c))
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// DeleteExam handles DELETE /api/candidates/:id/exams/:eid.
func (h *Handler) DeleteExam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	eid, ok := pathID(c, "eid")
	if !ok {
		return
	}
	if err := h.exam.Delete(c.Request.Context(), id, eid); err != nil {
		fail(c, err)
		return
	}
	response.OK(c, nil)
}

// AddInterviewQuestion handles POST /api/candidates/:id/interview-questions.
func (h *Handler) AddInterviewQuestion(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req InterviewQuestionRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.exam.AddInterviewQuestion(c.Request.Context(), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// RemoveInterviewQuestion handles DELETE /api/candidates/:id/interview-questions/:idx (the index counts from 0).
func (h *Handler) RemoveInterviewQuestion(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	idx, err := strconv.Atoi(c.Param("idx"))
	if err != nil || idx < 0 {
		response.Error(c, apperrors.Param("idx"))
		return
	}
	var req RemoveInterviewQuestionRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.exam.RemoveInterviewQuestion(c.Request.Context(), id, idx, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

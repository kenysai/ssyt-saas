package recruit

import (
	"net/http"

	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListCandidates handles GET /api/candidates.
func (h *Handler) ListCandidates(c *gin.Context) {
	f := &CandidateFilter{
		Page: 1, Status: c.Query("status"), JobTitle: c.Query("job_title"), BaseCity: c.Query("base_city"),
		DistrictCode: c.Query("district_code"),
		Keyword: c.Query("keyword"), Scope: c.Query("scope"), Direction: c.Query("direction"), Tag: c.Query("tag"),
		ReserveReason: c.Query("reserve_reason"), Degree: c.Query("degree"), Sort: c.Query("sort"), ExamRec: c.Query("exam_rec"),
		Light: c.Query("light") == "true", CreatorIDs: csv(c.Query("creator_ids")),
	}
	for _, s := range csv(c.Query("status_in")) {
		f.StatusIn = append(f.StatusIn, Status(s))
	}
	if v := c.Query("offer_status"); v != "" {
		if !ValidOfferStatus(v) {
			response.Error(c, apperrors.Param("offer_status"))
			return
		}
		f.OfferStatus = v
	}
	ints := []struct {
		name string
		dst  *int
		opt  **int
	}{
		{"job_id", &f.JobID, nil}, {"project_team_id", &f.ProjectTeamID, nil},
		{"page", &f.Page, nil}, {"page_size", &f.PageSize, nil},
		{"years_min", nil, &f.YearsMin}, {"years_max", nil, &f.YearsMax},
	}
	for _, in := range ints {
		n, set, ok := queryInt(c, in.name)
		if !ok {
			return
		}
		if set && in.dst != nil {
			*in.dst = n
		}
		if set && in.opt != nil {
			v := n
			*in.opt = &v
		}
	}
	page, err := h.service.ListCandidates(c.Request.Context(), f)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, page)
}

// CreatorOptions handles GET /api/candidates/creator-options.
func (h *Handler) CreatorOptions(c *gin.Context) {
	out, err := h.service.CreatorOptions(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// CreateCandidate handles POST /api/candidates.
func (h *Handler) CreateCandidate(c *gin.Context) {
	var req CreateCandidateRequest
	if !bind(c, &req) {
		return
	}
	d, err := h.service.CreateCandidate(c.Request.Context(), actor(c), &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, d)
}

// GetCandidate handles GET /api/candidates/:id.
func (h *Handler) GetCandidate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	d, err := h.service.GetCandidate(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// UpdateCandidate handles PUT /api/candidates/:id.
func (h *Handler) UpdateCandidate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateCandidateRequest
	if !bind(c, &req) {
		return
	}
	d, err := h.service.UpdateCandidate(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// ChangeStatus handles POST /api/candidates/:id/status.
func (h *Handler) ChangeStatus(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req ChangeStatusRequest
	if !bind(c, &req) {
		return
	}
	d, err := h.service.ChangeStatus(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// ToPool handles POST /api/candidates/:id/to-pool.
func (h *Handler) ToPool(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req ToPoolRequest
	if !bind(c, &req) {
		return
	}
	d, err := h.service.ToPool(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// Recommend handles POST /api/candidates/:id/recommend.
func (h *Handler) Recommend(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req RecommendRequest
	if !bind(c, &req) {
		return
	}
	d, err := h.service.Recommend(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// ListTimeline handles GET /api/candidates/:id/timeline.
func (h *Handler) ListTimeline(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.service.ListTimeline(c.Request.Context(), id)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, items)
}

// AddNote handles POST /api/candidates/:id/timeline.
func (h *Handler) AddNote(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req NoteRequest
	if !bind(c, &req) {
		return
	}
	item, err := h.service.AddNote(c.Request.Context(), actor(c), id, req.Content)
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, item)
}

// DeleteNote handles DELETE /api/candidates/:id/timeline/:eid.
func (h *Handler) DeleteNote(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	eid, ok := pathID(c, "eid")
	if !ok {
		return
	}
	if err := h.service.DeleteNote(c.Request.Context(), actor(c), id, eid); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeleteCandidate handles DELETE /api/candidates/:id (to the recycle bin).
func (h *Handler) DeleteCandidate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteCandidate(c.Request.Context(), actor(c), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ListTrash handles GET /api/candidates/trash.
func (h *Handler) ListTrash(c *gin.Context) {
	f := &TrashFilter{
		Page: 1, Keyword: c.Query("keyword"), DupOnly: c.Query("dup_only") == "true",
		Sort: c.Query("sort"), Order: c.Query("order"),
	}
	var ok bool
	var n int
	var set bool
	if n, set, ok = queryInt(c, "page"); !ok {
		return
	} else if set {
		f.Page = n
	}
	if n, set, ok = queryInt(c, "page_size"); !ok {
		return
	} else if set {
		f.PageSize = n
	}
	page, err := h.service.ListTrash(c.Request.Context(), f)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, page)
}

// RestoreCandidate handles POST /api/candidates/:id/restore.
func (h *Handler) RestoreCandidate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	d, err := h.service.RestoreCandidate(c.Request.Context(), actor(c), id)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

// RestoreBatch handles POST /api/candidates/trash/restore.
func (h *Handler) RestoreBatch(c *gin.Context) {
	var req IDsRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.service.RestoreBatch(c.Request.Context(), actor(c), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, res)
}

// PurgeBatch handles DELETE /api/candidates/trash/purge.
func (h *Handler) PurgeBatch(c *gin.Context) {
	var req IDsRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.service.PurgeBatch(c.Request.Context(), req.IDs)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, res)
}

// EmptyTrash handles DELETE /api/candidates/trash.
func (h *Handler) EmptyTrash(c *gin.Context) {
	res, err := h.service.EmptyTrash(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, res)
}

// PurgeCandidate handles DELETE /api/candidates/:id/purge.
func (h *Handler) PurgeCandidate(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.service.PurgeCandidate(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

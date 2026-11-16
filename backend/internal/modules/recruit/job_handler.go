package recruit

import (
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListJobs handles GET /api/jobs.
func (h *Handler) ListJobs(c *gin.Context) {
	f := &JobFilter{Status: c.Query("status"), BaseLocation: c.Query("base_location"), DistrictCode: c.Query("district_code")}
	n, set, ok := queryInt(c, "project_team_id")
	if !ok {
		return
	}
	if set {
		f.ProjectTeamID = n
	}
	out, err := h.service.ListJobs(c.Request.Context(), f)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// CreateJob handles POST /api/jobs.
func (h *Handler) CreateJob(c *gin.Context) {
	var req CreateJobRequest
	if !bind(c, &req) {
		return
	}
	j, err := h.service.CreateJob(c.Request.Context(), &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, j)
}

// UpdateJob handles PUT /api/jobs/:id.
func (h *Handler) UpdateJob(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateJobRequest
	if !bind(c, &req) {
		return
	}
	j, err := h.service.UpdateJob(c.Request.Context(), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, j)
}

// DeleteJob handles DELETE /api/jobs/:id.
func (h *Handler) DeleteJob(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteJob(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

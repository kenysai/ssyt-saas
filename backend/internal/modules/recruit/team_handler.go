package recruit

import (
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListTeams handles GET /api/project-teams.
func (h *Handler) ListTeams(c *gin.Context) {
	out, err := h.service.ListTeams(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, out)
}

// CreateTeam handles POST /api/project-teams.
func (h *Handler) CreateTeam(c *gin.Context) {
	var req CreateTeamRequest
	if !bind(c, &req) {
		return
	}
	t, err := h.service.CreateTeam(c.Request.Context(), &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Created(c, t)
}

// UpdateTeam handles PUT /api/project-teams/:id.
func (h *Handler) UpdateTeam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateTeamRequest
	if !bind(c, &req) {
		return
	}
	t, err := h.service.UpdateTeam(c.Request.Context(), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, t)
}

// DeleteTeam handles DELETE /api/project-teams/:id.
func (h *Handler) DeleteTeam(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteTeam(c.Request.Context(), id); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

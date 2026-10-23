package recruit

import (
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// PoolStats handles GET /api/candidates/pool-stats.
func (h *Handler) PoolStats(c *gin.Context) {
	st, err := h.service.PoolStats(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, st)
}

// EditPool handles PUT /api/candidates/:id/pool.
func (h *Handler) EditPool(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req PoolEditInput
	if !bind(c, &req) {
		return
	}
	d, err := h.service.EditPool(c.Request.Context(), actor(c), id, &req)
	if err != nil {
		fail(c, err)
		return
	}
	response.OK(c, d)
}

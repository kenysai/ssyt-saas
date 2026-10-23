package recruit

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// registerPoolRoutes registers the talent pool routes (called from RegisterRoutes). Like the other candidate
// routes they carry the recruitment owner scope: what is out of it is a 404, and the statistics count only what
// the user may see. The list of the pool itself is GET /api/candidates?scope=pool.
func (h *Handler) registerPoolRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("recruit:view")
	edit := rbac.RequireDBPermission("recruit:edit")
	scope := rbac.InjectRecruitScope()

	cands := r.Group("/candidates", scope)
	{
		cands.GET("/pool-stats", view, h.PoolStats)
		cands.PUT("/:id/pool", edit, h.EditPool)
	}
}

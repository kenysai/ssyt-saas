package recruit

import (
	"time"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// registerArchiveRoutes registers the historical resume library (called from RegisterRoutes). Its rows belong to no
// candidate and no recruiter, so the group carries NO recruitment owner scope: access is by permission. Reading the
// whole of a record needs recruit:archive-view; importing, choosing which columns recruiters see, retention and
// deleting need recruit:archive. (What a recruiter sees of a record on a duplicate hit is cut by FindArchiveHits.)
func (h *Handler) registerArchiveRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	read := rbac.RequireDBPermission("recruit:archive-view")
	manage := rbac.RequireDBPermission("recruit:archive")
	ah := &archiveHandler{svc: NewArchiveService(h.service.repo, zap.L())}

	upload := middleware.UploadLimits{
		MaxBytes: ArchiveMaxFileBytes + (1 << 20), ReadTimeout: 5 * time.Minute, WriteTimeout: 2 * time.Minute,
		TooLarge: func(c *gin.Context) { failIntake(c, &FileTooLargeError{MaxMB: ArchiveMaxFileBytes >> 20}) },
	}.Handler()

	g := r.Group("/resume-archive")
	{
		g.POST("/import", manage, upload, ah.Import)
		g.GET("", read, ah.List)
		g.GET("/stats", read, ah.Stats)
		g.PUT("/batches/:id", manage, ah.UpdateBatch)
		g.DELETE("/batches/:id", manage, ah.DeleteBatch)
		g.POST("/purge-expired", manage, ah.PurgeExpired)
	}
}

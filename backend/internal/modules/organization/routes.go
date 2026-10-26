package organization

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers department routes. Reads stay open to any
// authenticated user (department lists are used as pickers everywhere) and
// follow the request's data scope; writes require department:edit.
func RegisterRoutes(router *gin.RouterGroup, handler *Handler, rbacMiddleware *auth.RBACMiddleware) {
	edit := rbacMiddleware.RequireDBPermission("department:edit")
	scoped := auth.ScopeContext()

	depts := router.Group("/departments")
	{
		depts.GET("", scoped, handler.List)
		depts.GET("/tree", scoped, handler.Tree)
		depts.PUT("/reorder", edit, handler.Reorder)
		depts.POST("/import", edit, handler.Import)
		depts.GET("/:id", handler.Get)
		depts.POST("", edit, handler.Create)
		depts.PUT("/:id", edit, handler.Update)
		depts.PUT("/:id/move", edit, handler.Move)
		depts.GET("/:id/usage", edit, handler.Usage)
		depts.DELETE("/:id", edit, handler.Delete)
	}
}

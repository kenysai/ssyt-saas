package organization

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers department routes
func RegisterRoutes(router *gin.RouterGroup, handler *Handler) {
	depts := router.Group("/departments")
	{
		depts.GET("", handler.List)
		depts.GET("/tree", handler.Tree)
		depts.PUT("/reorder", handler.Reorder)
		depts.POST("/import", handler.Import)
		depts.GET("/:id", handler.Get)
		depts.POST("", handler.Create)
		depts.PUT("/:id", handler.Update)
		depts.DELETE("/:id", handler.Delete)
	}
}
package employee

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers employee routes
func RegisterRoutes(router *gin.RouterGroup, handler *Handler) {
	employees := router.Group("/employees")
	{
		employees.GET("", handler.List)
		employees.GET("/:id", handler.Get)
		employees.POST("", handler.Create)
		employees.PUT("/:id", handler.Update)
		employees.DELETE("/:id", handler.Delete)

		// Department assignment
		employees.POST("/:id/departments", handler.AssignDepartment)
		employees.DELETE("/:id/departments/:dept_id", handler.RemoveDepartment)

		// Resignation
		employees.POST("/:id/resign", handler.Resign)

		// Audit logs
		employees.GET("/:id/audit-logs", handler.GetAuditLogs)

		// Bulk import
		employees.POST("/import", handler.Import)
	}
}
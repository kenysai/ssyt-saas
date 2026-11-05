package employee

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers employee routes.
// Route permissions use the DB-seeded permission codes (see migration
// 000009 / 000027), checked via RequireDBPermission.
func RegisterRoutes(router *gin.RouterGroup, handler *Handler, rbacMiddleware *auth.RBACMiddleware) {
	employees := router.Group("/employees")
	{
		employees.GET("", rbacMiddleware.RequireDBPermission("employee:view"), handler.List)
		// A picker's worth of people, open to whoever has a page that needs to choose one.
		employees.GET("/options", rbacMiddleware.RequireAnyDBPermission("employee:view", "allocation:view", "project:view", "recruit:view", "asset:view", "department:edit"), handler.Options)
		// The Base地 field's options; whoever may write an employee needs them too.
		employees.GET("/base-cities", rbacMiddleware.RequireAnyDBPermission("employee:view", "employee:create", "employee:edit"), handler.BaseCities)
		employees.GET("/:id", rbacMiddleware.RequireDBPermission("employee:view"), handler.Get)
		employees.POST("", rbacMiddleware.RequireDBPermission("employee:create"), handler.Create)
		employees.PUT("/:id", rbacMiddleware.RequireDBPermission("employee:edit"), handler.Update)
		employees.DELETE("/:id", rbacMiddleware.RequireDBPermission("employee:delete"), handler.Delete)

		// Department assignment
		employees.POST("/:id/departments", rbacMiddleware.RequireDBPermission("employee:edit"), handler.AssignDepartment)
		employees.DELETE("/:id/departments/:dept_id", rbacMiddleware.RequireDBPermission("employee:edit"), handler.RemoveDepartment)

		// Resignation
		employees.POST("/:id/resign", rbacMiddleware.RequireDBPermission("employee:delete"), handler.Resign)

		// The history of the person: postings and project stays, read only.
		employees.GET("/:id/timeline", rbacMiddleware.RequireDBPermission("employee:view"), handler.Timeline)

		// Audit logs
		employees.GET("/:id/audit-logs", rbacMiddleware.RequireDBPermission("employee:view"), handler.GetAuditLogs)

		// Pay history: employee:view-salary reads it, employee:edit-salary writes it (both inside the data scope).
		// employee:view-sensitive guards the personal fields in the employee payload instead.
		employees.GET("/:id/salary-records", rbacMiddleware.RequireDBPermission("employee:view-salary"), handler.ListSalaryRecords)
		employees.POST("/:id/salary-records", rbacMiddleware.RequireDBPermission("employee:edit-salary"), handler.CreateSalaryRecord)
		employees.DELETE("/:id/salary-records/:record_id", rbacMiddleware.RequireDBPermission("employee:edit-salary"), handler.DeleteSalaryRecord)

		// Rewards and penalties: employee:view-discipline reads, employee:edit-discipline writes (both inside the data scope).
		employees.GET("/:id/discipline-records", rbacMiddleware.RequireDBPermission("employee:view-discipline"), handler.ListDisciplineRecords)
		employees.POST("/:id/discipline-records", rbacMiddleware.RequireDBPermission("employee:edit-discipline"), handler.CreateDisciplineRecord)
		employees.DELETE("/:id/discipline-records/:record_id", rbacMiddleware.RequireDBPermission("employee:edit-discipline"), handler.DeleteDisciplineRecord)
		employees.GET("/:id/discipline-records/:record_id/attachments", rbacMiddleware.RequireDBPermission("employee:view-discipline"), handler.ListDisciplineAttachments)
		employees.POST("/:id/discipline-records/:record_id/attachments", rbacMiddleware.RequireDBPermission("employee:edit-discipline"), handler.UploadDisciplineAttachment)
		employees.GET("/:id/discipline-records/:record_id/attachments/:attachment_id", rbacMiddleware.RequireDBPermission("employee:view-discipline"), handler.DownloadDisciplineAttachment)
		employees.DELETE("/:id/discipline-records/:record_id/attachments/:attachment_id", rbacMiddleware.RequireDBPermission("employee:edit-discipline"), handler.DeleteDisciplineAttachment)

		// Bulk import
		employees.POST("/import", rbacMiddleware.RequireDBPermission("employee:edit"), handler.Import)
	}
}

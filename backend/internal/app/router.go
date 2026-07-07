package app

import (
	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/modules/admin"
	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/asset"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/modules/organization"
	"github.com/dgt-saas/backend/internal/modules/position_config"
	"github.com/dgt-saas/backend/internal/modules/project"
	"github.com/dgt-saas/backend/internal/modules/recruitment"
	"github.com/dgt-saas/backend/internal/modules/tech_stack_config"
	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Router struct {
	Engine *gin.Engine
}

func NewRouter(
	cfg *config.Config,
	log *zap.Logger,
	authHandler *auth.Handler,
	userHandler *auth.UserHandler,
	authMiddleware *auth.AuthMiddleware,
	rbacMiddleware *auth.RBACMiddleware,
	adminHandler *admin.Handler,
	deptHandler *organization.Handler,
	empHandler *employee.Handler,
	projectHandler *project.Handler,
	allocationHandler *allocation.Handler,
	recruitmentHandler *recruitment.Handler,
	wecomHandler *wecom.Handler,
	positionConfigHandler *position_config.Handler,
	techStackHandler *tech_stack_config.Handler,
	assetHandler *asset.Handler,
) *Router {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// Global middleware
	engine.Use(middleware.Recovery(log))
	engine.Use(middleware.Logging(log))
	corsOrigins := cfg.AllowedOrigins()
	engine.Use(middleware.CORS(corsOrigins))

	// Health check
	engine.GET("/health", func(c *gin.Context) {
		response.OK(c, gin.H{
			"status": "healthy",
		})
	})

	// API routes
	api := engine.Group("/api")
	{
		// Ping endpoint
		api.GET("/ping", func(c *gin.Context) {
			response.OK(c, gin.H{
				"message": "pong",
			})
		})

		// Auth routes (public + protected)
		if authHandler != nil {
			auth.RegisterRoutes(api, authHandler, authMiddleware)
		}

		// Protected routes
		protected := api.Group("")
		protected.Use(authMiddleware.RequireAuth())
		protected.Use(rbacMiddleware.InjectDataScope())
		{
			// User & Role management routes (require admin role)
			if userHandler != nil {
				userHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Organization routes
			if deptHandler != nil {
				organization.RegisterRoutes(protected, deptHandler)
			}

			// Employee routes
			if empHandler != nil {
				employee.RegisterRoutes(protected, empHandler)
			}

			// Project routes
			if projectHandler != nil {
				projectHandler.RegisterRoutes(protected)
			}

			// Allocation routes
			if allocationHandler != nil {
				allocationHandler.RegisterRoutes(protected)
			}

			// Recruitment (HR) routes
			if recruitmentHandler != nil {
				recruitmentHandler.RegisterRoutes(protected)
			}

			// Position config routes
			if positionConfigHandler != nil {
				positionConfigHandler.RegisterRoutes(protected)
			}

			// Tech stack config routes
			if techStackHandler != nil {
				techStackHandler.RegisterRoutes(protected)
			}

			// Asset routes (require admin or administration role)
			if assetHandler != nil {
				assetGroup := protected.Group("")
				assetGroup.Use(rbacMiddleware.RequireRole("admin", "administration"))
				assetHandler.RegisterRoutes(assetGroup)
			}

			// WeCom routes
			if wecomHandler != nil {
				wecomGroup := protected.Group("/wecom")
				wecomHandler.RegisterRoutes(wecomGroup)
			}

			// Admin routes (require admin role)
			adminGroup := protected.Group("/admin")
			adminGroup.Use(rbacMiddleware.RequireRole("admin"))
			adminHandler.RegisterRoutes(adminGroup)
		}
	}

	return &Router{Engine: engine}
}
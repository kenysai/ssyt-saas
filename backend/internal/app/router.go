package app

import (
	"time"

	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/modules/admin"
	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/asset"
	"github.com/dgt-saas/backend/internal/modules/invoice"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/modules/exam"
	"github.com/dgt-saas/backend/internal/modules/organization"
	"github.com/dgt-saas/backend/internal/modules/position_config"
	"github.com/dgt-saas/backend/internal/modules/project"
	"github.com/dgt-saas/backend/internal/modules/recruitment"
	"github.com/dgt-saas/backend/internal/modules/report"
	"github.com/dgt-saas/backend/internal/modules/tech_stack_config"
	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

type Router struct {
	Engine *gin.Engine
}

func NewRouter(
	cfg *config.Config,
	log *zap.Logger,
	redisClient *redis.Client,
	authHandler *auth.Handler,
	userHandler *auth.UserHandler,
	passkeyHandler *auth.PasskeyHandler,
	activationHandler *auth.ActivationHandler,
	authMiddleware *auth.AuthMiddleware,
	rbacMiddleware *auth.RBACMiddleware,
	adminHandler *admin.Handler,
	deptHandler *organization.Handler,
	empHandler *employee.Handler,
	projectHandler *project.Handler,
	allocationHandler *allocation.Handler,
	recruitmentHandler *recruitment.Handler,
	examHandler *exam.Handler,
	wecomHandler *wecom.Handler,
	wecomCallbackHandler *wecom.CallbackHandler,
	positionConfigHandler *position_config.Handler,
	techStackHandler *tech_stack_config.Handler,
	assetHandler *asset.Handler,
	companyHandler *company.Handler,
	reportHandler *report.Handler,
	invoiceHandler *invoice.Handler,
) *Router {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	// Only trust X-Forwarded-For from known proxies; otherwise ClientIP() would
	// honour client-supplied headers and per-IP rate limiting could be bypassed.
	if err := engine.SetTrustedProxies(cfg.TrustedProxyList()); err != nil {
		log.Fatal("invalid TRUSTED_PROXIES", zap.Error(err))
	}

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
			auth.RegisterRoutes(api, authHandler, passkeyHandler, activationHandler, authMiddleware, redisClient)
		}

		// Public routes: token-based access (offer self-service, interviewer
		// feedback, exam links) instead of JWT auth. No RequireAuth/InjectDataScope.
		// Rate limited by IP since there's no authenticated user to key on.
		public := api.Group("/public")
		public.Use(middleware.RateLimitByIP(redisClient, "public", 30, time.Minute))
		if recruitmentHandler != nil {
			recruitmentHandler.RegisterPublicRoutes(public, redisClient)
		}
		if examHandler != nil {
			examHandler.RegisterPublicRoutes(public, redisClient)
		}

		// WeCom "接收消息与事件" callback: public (WeCom servers can't send a
		// JWT); authenticity is enforced by msg_signature + AES decryption +
		// corp id check. Only registered when token/AES key are configured.
		if wecomCallbackHandler != nil {
			wecomCallbackHandler.RegisterPublicRoutes(api)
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
				organization.RegisterRoutes(protected, deptHandler, rbacMiddleware)
			}

			// Employee routes
			if empHandler != nil {
				employee.RegisterRoutes(protected, empHandler, rbacMiddleware)
			}

			// Project routes
			if projectHandler != nil {
				projectHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Allocation routes
			if allocationHandler != nil {
				allocationHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Recruitment (HR) routes
			if recruitmentHandler != nil {
				recruitmentHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Exam (AI written exam) routes
			if examHandler != nil {
				examHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Report routes (read-only)
			if reportHandler != nil {
				reportHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Company routes
			if companyHandler != nil {
				companyHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Position config routes
			if positionConfigHandler != nil {
				positionConfigHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Tech stack config routes
			if techStackHandler != nil {
				techStackHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Asset routes (require admin or administration role)
			if assetHandler != nil {
				assetGroup := protected.Group("")
				assetGroup.Use(rbacMiddleware.RequireRole("admin", "administration"))
				assetHandler.RegisterRoutes(assetGroup)
			}

			// Toolbox: invoice generator
			if invoiceHandler != nil {
				invoiceHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// WeCom routes
			if wecomHandler != nil {
				wecomGroup := protected.Group("/wecom")
				wecomHandler.RegisterRoutes(wecomGroup, rbacMiddleware)
			}

			// Admin routes (require admin role)
			adminGroup := protected.Group("/admin")
			adminGroup.Use(rbacMiddleware.RequireRole("admin"))
			adminHandler.RegisterRoutes(adminGroup)
		}
	}

	return &Router{Engine: engine}
}

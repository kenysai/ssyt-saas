package app

import (
	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/modules/admin"
	"github.com/dgt-saas/backend/internal/modules/allocation"
	"github.com/dgt-saas/backend/internal/modules/asset"
	"github.com/dgt-saas/backend/internal/modules/assignmentlog"
	"github.com/dgt-saas/backend/internal/modules/auditlog"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/basecity"
	"github.com/dgt-saas/backend/internal/modules/company"
	"github.com/dgt-saas/backend/internal/modules/district"
	"github.com/dgt-saas/backend/internal/modules/employee"
	"github.com/dgt-saas/backend/internal/modules/invoice"
	"github.com/dgt-saas/backend/internal/modules/organization"
	"github.com/dgt-saas/backend/internal/modules/position_config"
	"github.com/dgt-saas/backend/internal/modules/project"
	"github.com/dgt-saas/backend/internal/modules/recruit"
	"github.com/dgt-saas/backend/internal/modules/report"
	"github.com/dgt-saas/backend/internal/modules/settlement"
	"github.com/dgt-saas/backend/internal/modules/tech_stack_config"
	"github.com/dgt-saas/backend/internal/modules/wecom"
	"github.com/dgt-saas/backend/internal/modules/workplace"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
	changeLogHandler *assignmentlog.Handler,
	wecomHandler *wecom.Handler,
	wecomCallbackHandler *wecom.CallbackHandler,
	positionConfigHandler *position_config.Handler,
	techStackHandler *tech_stack_config.Handler,
	assetHandler *asset.Handler,
	companyHandler *company.Handler,
	workplaceHandler *workplace.Handler,
	baseCityHandler *basecity.Handler,
	districtHandler *district.Handler,
	settlementHandler *settlement.Handler,
	reportHandler *report.Handler,
	invoiceHandler *invoice.Handler,
	recruitHandler *recruit.Handler,
	auditRecorder *audit.Recorder,
	auditOptions audit.Options,
	auditHandler *auditlog.Handler,
) *Router {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()
	// Binding errors name a field by its JSON name (response.BindError).
	response.UseJSONFieldNames()

	// Only trust X-Forwarded-For from known proxies; otherwise ClientIP() would
	// honour client-supplied headers and per-IP rate limiting could be bypassed.
	if err := engine.SetTrustedProxies(cfg.TrustedProxyList()); err != nil {
		log.Fatal("invalid TRUSTED_PROXIES", zap.Error(err))
	}

	// Global middleware
	engine.Use(middleware.Recovery(log))
	engine.Use(middleware.Logging(log))
	// Audit sits after Logging and before CORS and authentication: it sees every request (the 401s and 403s that
	// authentication produces included) and reads the identity only after the chain has run. nil = auditing off.
	if auditRecorder != nil {
		engine.Use(audit.Middleware(auditRecorder, auditActor, auditOptions))
	}
	corsOrigins := cfg.AllowedOrigins()
	engine.Use(middleware.CORS(corsOrigins))

	// An unknown path is answered like every other error, not with gin's plain-text "404 page not found".
	engine.NoRoute(func(c *gin.Context) { response.Error(c, apperrors.RouteNotFound) })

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

		// WeCom "接收消息与事件" callback: public (WeCom servers can't send a
		// JWT); authenticity is enforced by msg_signature + AES decryption +
		// corp id check. Only registered when token/AES key are configured.
		if wecomCallbackHandler != nil {
			wecomCallbackHandler.RegisterPublicRoutes(api)
		}

		// Recruitment: public pages opened from a link, no sign-in: the interviewer's feedback link (its token is the
		// authorisation) and the offer link (the token and the candidate's phone digits are the credentials).
		if recruitHandler != nil {
			recruitHandler.RegisterPublicRoutes(api, redisClient)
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
			if changeLogHandler != nil {
				changeLogHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Audit trail viewer (audit:view; read-only, there is no API that changes an event)
			if auditHandler != nil {
				auditHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Report routes (read-only)
			if reportHandler != nil {
				reportHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Company routes
			if companyHandler != nil {
				companyHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Workplace and base city configuration routes
			if workplaceHandler != nil {
				workplaceHandler.RegisterRoutes(protected, rbacMiddleware)
			}
			if baseCityHandler != nil {
				baseCityHandler.RegisterRoutes(protected, rbacMiddleware)
			}
			// The province/city dictionary: read by any signed-in user (the Base地 pickers cache it).
			if districtHandler != nil {
				districtHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Internal settlement routes
			if settlementHandler != nil {
				settlementHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Position config routes
			if positionConfigHandler != nil {
				positionConfigHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Tech stack config routes
			if techStackHandler != nil {
				techStackHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Asset routes (each route needs its own asset:* permission)
			if assetHandler != nil {
				assetHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Toolbox: invoice generator
			if invoiceHandler != nil {
				invoiceHandler.RegisterRoutes(protected, rbacMiddleware)
			}

			// Recruitment: candidates, vacancies, project teams (each route needs its own recruit:* permission)
			if recruitHandler != nil {
				recruitHandler.RegisterRoutes(protected, rbacMiddleware)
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

// auditActor reads who made the request from what authentication left in the gin context.
func auditActor(c *gin.Context) audit.Actor {
	a := audit.Actor{
		UserID:     auth.GetUserID(c),
		EmployeeID: auth.GetEmployeeID(c),
		Roles:      auth.GetRoles(c),
		DataScope:  c.GetString("data_scope"), // unset when the request was refused before the scope was loaded
	}
	if claims := auth.GetClaims(c); claims != nil {
		a.Name = claims.Name
	}
	return a
}

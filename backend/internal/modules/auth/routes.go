package auth

import (
	"time"

	"github.com/dgt-saas/backend/internal/pkg/middleware"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Password login brute-force guard: max attempts per client IP per window.
const (
	localLoginRateLimit  = 10
	localLoginRateWindow = time.Minute

	// Activation links are 256-bit random, so guessing one is not realistic; the limit
	// is there to keep the public endpoints from being used as a free probe.
	activationRateLimit  = 30
	activationRateWindow = time.Minute
)

// RegisterRoutes registers auth routes
func RegisterRoutes(router *gin.RouterGroup, handler *Handler, passkeyHandler *PasskeyHandler, activation *ActivationHandler, authMiddleware *AuthMiddleware, redisClient *redis.Client) {
	auth := router.Group("/auth")
	{
		// Public routes
		auth.POST("/login", handler.Login)
		auth.POST("/login/local",
			middleware.RateLimitByIP(redisClient, "login-local", localLoginRateLimit, localLoginRateWindow),
			handler.LocalLogin)
		auth.POST("/refresh", handler.RefreshToken)
		auth.GET("/login-options", handler.LoginOptions)
		auth.GET("/mock-roles", handler.MockRoles)
		auth.GET("/wecom/qr-url", handler.WeComQRURL)
		auth.GET("/wecom/oauth-url", handler.WeComOAuthURL)

		// Activation links: a person with no password and no session proves they hold a
		// one-time link and registers a Passkey. Rate limited like the other public
		// sign-in endpoints; every bad link gets the same answer.
		if activation != nil {
			act := auth.Group("/activate/:token",
				middleware.RateLimitByIP(redisClient, "activate", activationRateLimit, activationRateWindow))
			act.GET("", activation.Preview)
			act.POST("/begin", activation.Begin)
			act.POST("/finish", activation.Finish)
		}

		// Passkey public routes (login ceremony — no JWT required)
		if passkeyHandler != nil {
			auth.POST("/passkey/login/begin", passkeyHandler.LoginBegin)
			auth.POST("/passkey/login/finish", passkeyHandler.LoginFinish)
		}

		// Protected routes (require authentication)
		authProtected := auth.Group("")
		authProtected.Use(authMiddleware.RequireAuth())
		{
			authProtected.POST("/logout", handler.Logout)
			authProtected.GET("/me", handler.Me)
			authProtected.GET("/me/profile", handler.GetMyProfile)
			authProtected.GET("/me/menus", handler.MyMenus)
			authProtected.GET("/me/permissions", handler.MyPermissions)
			authProtected.PATCH("/me/password", handler.ChangeMyPassword)
			authProtected.POST("/me/wecom/bind", handler.BindWeComUser)
			authProtected.DELETE("/me/wecom/bind", handler.UnbindWeComUser)

			// Passkey management (authenticated)
			if passkeyHandler != nil {
				authProtected.GET("/passkey", passkeyHandler.List)
				authProtected.POST("/passkey/register/begin", passkeyHandler.RegisterBegin)
				authProtected.POST("/passkey/register/finish", passkeyHandler.RegisterFinish)
				authProtected.DELETE("/passkey/:id", passkeyHandler.Delete)
			}
		}
	}
}
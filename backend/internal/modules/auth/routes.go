package auth

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers auth routes
func RegisterRoutes(router *gin.RouterGroup, handler *Handler, passkeyHandler *PasskeyHandler, authMiddleware *AuthMiddleware) {
	auth := router.Group("/auth")
	{
		// Public routes
		auth.POST("/login", handler.Login)
		auth.POST("/login/local", handler.LocalLogin)
		auth.POST("/refresh", handler.RefreshToken)
		auth.GET("/wecom/qr-url", handler.WeComQRURL)
		auth.GET("/wecom/oauth-url", handler.WeComOAuthURL)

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
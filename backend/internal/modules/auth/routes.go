package auth

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes registers auth routes
func RegisterRoutes(router *gin.RouterGroup, handler *Handler, authMiddleware *AuthMiddleware) {
	auth := router.Group("/auth")
	{
		// Public routes
		auth.POST("/login", handler.Login)
		auth.POST("/login/local", handler.LocalLogin)
		auth.POST("/refresh", handler.RefreshToken)
		auth.GET("/wecom/qr-url", handler.WeComQRURL)

		// Protected routes (require authentication)
		authProtected := auth.Group("")
		authProtected.Use(authMiddleware.RequireAuth())
		{
			authProtected.POST("/logout", handler.Logout)
			authProtected.GET("/me", handler.Me)
			authProtected.GET("/me/menus", handler.MyMenus)
			authProtected.GET("/me/permissions", handler.MyPermissions)
		}
	}
}
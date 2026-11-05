package settlement

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reading a settlement and keeping its prices are different jobs (settlement:view / settlement:manage).
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	view := rbacMiddleware.RequireDBPermission("settlement:view")
	manage := rbacMiddleware.RequireDBPermission("settlement:manage")
	g := r.Group("/settlement")
	{
		g.GET("/rates", view, h.ListRates)
		g.POST("/rates", manage, h.CreateRate)
	}
}

// ListRates handles GET /settlement/rates
func (h *Handler) ListRates(c *gin.Context) {
	cards, err := h.service.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, cards)
}

// CreateRate handles POST /settlement/rates
func (h *Handler) CreateRate(c *gin.Context) {
	var req CreateRateCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	card, err := h.service.Create(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, card)
}

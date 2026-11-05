package settlement

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	// rbac answers the one question the routes cannot: whether the caller closes months, or only reads their own.
	rbac *auth.RBACMiddleware
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reading a settlement and keeping its prices are different jobs (settlement:view / settlement:manage).
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	h.rbac = rbacMiddleware
	view := rbacMiddleware.RequireDBPermission("settlement:view")
	manage := rbacMiddleware.RequireDBPermission("settlement:manage")
	g := r.Group("/settlement")
	{
		g.GET("/rates", view, h.ListRates)
		g.POST("/rates", manage, h.CreateRate)
		g.GET("/months/:month", view, h.GetMonth)
		g.POST("/months/:month/close", manage, h.CloseMonth)
	}
}

// GetMonth handles GET /settlement/months/:month
func (h *Handler) GetMonth(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	reach, err := h.reach(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.service.Month(c.Request.Context(), month, reach)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// CloseMonth handles POST /settlement/months/:month/close
func (h *Handler) CloseMonth(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.service.Close(c.Request.Context(), month, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// reach is what the caller may read: everything for whoever closes the months, only the pairs of their own BUs for
// everyone else - a BU leader is never shown another pair's money.
func (h *Handler) reach(c *gin.Context) (Reach, error) {
	if h.rbac == nil || h.rbac.HasDBPermission(c, "settlement:manage") {
		return Reach{All: true}, nil
	}
	bus, err := h.service.BUsOf(c.Request.Context(), auth.GetEmployeeID(c))
	if err != nil {
		return Reach{}, err
	}
	return Reach{BUs: bus}, nil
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

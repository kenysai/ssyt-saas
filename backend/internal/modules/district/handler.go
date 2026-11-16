package district

import (
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes registers the dictionary read. It needs no permission: it is reference data every form that asks
// for a Base地 needs (an employee form, a vacancy, a workplace), like the other picker reads, and it never says
// anything about a person. rbacMiddleware is unused here and kept for the shape the other modules register with.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	g := r.Group("/districts")
	{
		g.GET("", h.List)
	}
}

// List handles GET /districts: the whole tree, flat and by code.
func (h *Handler) List(c *gin.Context) {
	items, err := h.service.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

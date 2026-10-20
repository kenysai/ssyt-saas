package workplace

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reads open to any authenticated user (the employee form needs them); writes need config:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	edit := rbacMiddleware.RequireDBPermission("config:edit")
	g := r.Group("/workplaces")
	{
		g.GET("", h.List)
		g.POST("", edit, h.Create)
		g.PUT("/:id", edit, h.Update)
		g.DELETE("/:id", edit, h.Delete)
	}
}

// List handles GET /workplaces?company_id=&active=true|false&q= (company_id a positive id, active only true or
// false; a bad one is refused rather than ignored, like the employee list).
func (h *Handler) List(c *gin.Context) {
	f := Filter{Query: c.Query("q")}
	if v := c.Query("company_id"); v != "" {
		id, err := strconv.Atoi(v)
		if err != nil || id <= 0 {
			response.Error(c, apperrors.Param("company_id"))
			return
		}
		f.CompanyID = &id
	}
	switch v := c.Query("active"); v {
	case "":
	case "true", "false":
		active := v == "true"
		f.Active = &active
	default:
		response.Error(c, apperrors.Param("active"))
		return
	}
	items, err := h.service.List(c.Request.Context(), f)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) Create(c *gin.Context) {
	var req SaveWorkplaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	item, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req SaveWorkplaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	item, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

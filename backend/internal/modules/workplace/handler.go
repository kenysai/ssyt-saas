package workplace

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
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

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrDuplicateName), errors.Is(err, ErrHasEmployees):
		response.Conflict(c, err.Error())
	case errors.Is(err, ErrCompanyRequired), errors.Is(err, ErrCompanyNotFound), errors.Is(err, ErrCompanyImmutable),
		errors.Is(err, ErrNameRequired), errors.Is(err, ErrNameTooLong), errors.Is(err, ErrAliasTooLong),
		errors.Is(err, ErrAddressTooLong), errors.Is(err, ErrActiveRequired):
		response.BadRequest(c, err.Error())
	default:
		zap.L().Error("workplace request failed", zap.Error(err))
		response.InternalError(c, "Internal error")
	}
}

// List handles GET /workplaces?company_id=&active=true&q=
func (h *Handler) List(c *gin.Context) {
	f := Filter{ActiveOnly: c.Query("active") == "true", Query: c.Query("q")}
	if v := c.Query("company_id"); v != "" {
		id, err := strconv.Atoi(v)
		if err != nil {
			response.BadRequest(c, "invalid company_id")
			return
		}
		f.CompanyID = &id
	}
	items, err := h.service.List(c.Request.Context(), f)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) Create(c *gin.Context) {
	var req SaveWorkplaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Created(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req SaveWorkplaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.OK(c, item)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.NoContent(c)
}

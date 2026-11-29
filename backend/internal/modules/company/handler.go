package company

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	rbac    *auth.RBACMiddleware
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reads open to any authenticated user; writes need config:edit.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	h.rbac = rbacMiddleware
	edit := rbacMiddleware.RequireDBPermission("config:edit")
	g := r.Group("/companies")
	{
		g.GET("", h.List)
		g.POST("", edit, h.Create)
		g.PUT("/:id", edit, h.Update)
		g.DELETE("/:id", edit, h.Delete)
		g.POST("/:id/default", edit, h.SetDefault)
		g.PUT("/:id/wecom-synced", edit, h.SetWeComSynced)
		g.POST("/:id/disable", edit, h.Disable)
		g.POST("/:id/enable", edit, h.Enable)
	}
}

// List handles GET /companies?active_only=true (only the companies that may still issue offers).
func (h *Handler) List(c *gin.Context) {
	activeOnly := false
	switch v := c.Query("active_only"); v {
	case "":
	case "true", "false":
		activeOnly = v == "true"
	default:
		response.Error(c, apperrors.Param("active_only"))
		return
	}
	items, err := h.service.List(c.Request.Context(), activeOnly)
	if err != nil {
		response.Error(c, err)
		return
	}
	if !h.seesOfferDetails(c) {
		for _, it := range items {
			it.hideOfferDetails()
		}
	}
	response.OK(c, items)
}

// seesOfferDetails: what a company says in an offer letter is for those who edit the configuration or work with
// offers; everybody else gets the company as the employee screens know it.
func (h *Handler) seesOfferDetails(c *gin.Context) bool {
	if h.rbac == nil {
		return false
	}
	for _, p := range []string{"config:edit", "recruit:offer", "recruit:view"} {
		if h.rbac.HasDBPermission(c, p) {
			return true
		}
	}
	return false
}

func (h *Handler) Create(c *gin.Context) {
	var req SaveCompanyRequest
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
	var req SaveCompanyRequest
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

func (h *Handler) SetDefault(c *gin.Context) {
	h.change(c, func(id int) (*Company, error) { return h.service.SetDefault(c.Request.Context(), id) })
}

// SetWeComSynced handles PUT /companies/:id/wecom-synced {"is_wecom_synced": bool}: the switch in the company list.
func (h *Handler) SetWeComSynced(c *gin.Context) {
	var req struct {
		IsWeComSynced *bool `json:"is_wecom_synced"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.IsWeComSynced == nil {
		response.Error(c, ErrWeComSyncedRequired)
		return
	}
	h.change(c, func(id int) (*Company, error) {
		return h.service.SetWeComSynced(c.Request.Context(), id, *req.IsWeComSynced)
	})
}

func (h *Handler) Disable(c *gin.Context) {
	h.change(c, func(id int) (*Company, error) { return h.service.SetActive(c.Request.Context(), id, false) })
}

func (h *Handler) Enable(c *gin.Context) {
	h.change(c, func(id int) (*Company, error) { return h.service.SetActive(c.Request.Context(), id, true) })
}

// change runs one of the state changes of a company named by :id and answers with the company.
func (h *Handler) change(c *gin.Context, do func(id int) (*Company, error)) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	item, err := do(id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, item)
}

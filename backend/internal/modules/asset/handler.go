package asset

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers the asset routes. Each route needs the permission for what it does, so a role can be
// given just reading, or reading and handing assets out, without being the administration role by name:
// asset:view reads, asset:create adds an asset, asset:edit changes assets and their categories and hands them
// out, repairs or retires them, asset:delete deletes. Admin passes every check.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("asset:view")
	create := rbac.RequireDBPermission("asset:create")
	edit := rbac.RequireDBPermission("asset:edit")
	del := rbac.RequireDBPermission("asset:delete")

	assets := r.Group("/assets")
	{
		assets.GET("", view, h.List)
		assets.POST("", create, h.Create)
		assets.GET("/stats", view, h.Stats)
		assets.GET("/snapshot", view, h.Snapshot)
		assets.GET("/categories", view, h.ListCategories)
		assets.POST("/categories", edit, h.CreateCategory)
		assets.POST("/categories/import", edit, h.ImportCategories)
		assets.PUT("/categories/:cid", edit, h.UpdateCategory)
		assets.DELETE("/categories/:cid", edit, h.DeleteCategory)
		assets.GET("/:id", view, h.GetByID)
		assets.PUT("/:id", edit, h.Update)
		assets.DELETE("/:id", del, h.Delete)
		assets.POST("/:id/assign", edit, h.Assign)
		assets.POST("/:id/unassign", edit, h.Unassign)
		assets.POST("/:id/repair-start", edit, h.RepairStart)
		assets.POST("/:id/repair-end", edit, h.RepairEnd)
		assets.POST("/:id/outbound", edit, h.Outbound)
		assets.GET("/:id/events", view, h.ListEvents)
	}
}

// --- Categories ---

func (h *Handler) ListCategories(c *gin.Context) {
	items, err := h.service.ListCategories(c.Request.Context())
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, items)
}

func (h *Handler) CreateCategory(c *gin.Context) {
	var req CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cat, err := h.service.CreateCategory(c.Request.Context(), req.Name)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Created(c, cat)
}

func (h *Handler) UpdateCategory(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("cid"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cat, err := h.service.UpdateCategory(c.Request.Context(), id, req.Name)
	if err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			response.NotFound(c, "category not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, cat)
}

func (h *Handler) ImportCategories(c *gin.Context) {
	var req ImportCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}
	result, err := h.service.ImportCategories(c.Request.Context(), &req)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}
	response.OK(c, result)
}

func (h *Handler) DeleteCategory(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("cid"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.DeleteCategory(c.Request.Context(), id); err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.NoContent(c)
}

// --- Assets ---

func (h *Handler) List(c *gin.Context) {
	f := AssetFilter{
		Keyword:   c.Query("keyword"),
		AssetType: c.Query("asset_type"),
		Status:    c.Query("status"),
	}
	if p, err := strconv.Atoi(c.DefaultQuery("page", "1")); err == nil {
		f.Page = p
	}
	if ps, err := strconv.Atoi(c.DefaultQuery("page_size", "20")); err == nil {
		f.PageSize = ps
	}
	f.Page, f.PageSize = pagination.Normalize(f.Page, f.PageSize)
	if auth.GetDataScope(c) == "department" {
		f.DeptScoped = true
		f.DepartmentIDs = auth.GetScopeDeptIDs(c)
	}
	result, err := h.service.List(c.Request.Context(), f)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetByID(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	a, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			response.NotFound(c, "asset not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, a)
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	a, err := h.service.Create(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Created(c, a)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req UpdateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	a, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			response.NotFound(c, "asset not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, a)
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			response.NotFound(c, "asset not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}
	response.NoContent(c)
}

func (h *Handler) Assign(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req AssignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	a, err := h.service.Assign(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) Unassign(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req ActionRequest
	c.ShouldBindJSON(&req)
	a, err := h.service.Unassign(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) RepairStart(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req ActionRequest
	c.ShouldBindJSON(&req)
	a, err := h.service.RepairStart(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) RepairEnd(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req ActionRequest
	c.ShouldBindJSON(&req)
	a, err := h.service.RepairEnd(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) Outbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req ActionRequest
	c.ShouldBindJSON(&req)
	a, err := h.service.Outbound(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) ListEvents(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	events, err := h.service.ListEvents(c.Request.Context(), id)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, events)
}

func (h *Handler) Stats(c *gin.Context) {
	stats, err := h.service.Stats(c.Request.Context())
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.OK(c, stats)
}

func (h *Handler) Snapshot(c *gin.Context) {
	date := c.Query("date")
	if date == "" {
		response.BadRequest(c, "date parameter required (YYYY-MM-DD)")
		return
	}
	items, err := h.service.Snapshot(c.Request.Context(), date)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, items)
}

func (h *Handler) handleActionError(c *gin.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrAssetNotFound) {
		response.NotFound(c, "asset not found")
	} else if errors.Is(err, ErrInvalidTransition) {
		response.BadRequest(c, err.Error())
	} else {
		response.InternalError(c, err.Error())
	}
	return err
}

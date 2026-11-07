package asset

import (
	"errors"
	"io"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"github.com/dgt-saas/backend/internal/pkg/pagination"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	rbac    *auth.RBACMiddleware
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes registers the asset routes. Each route needs the permission for what it does, so a role can be
// given just reading, or reading and handing assets out, without being the administration role by name:
// asset:view reads, asset:create adds an asset, asset:edit changes assets and their categories and hands them
// out, repairs or retires them, asset:delete deletes. Admin passes every check.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	h.rbac = rbac
	view := rbac.RequireDBPermission("asset:view")
	create := rbac.RequireDBPermission("asset:create")
	edit := rbac.RequireDBPermission("asset:edit")
	del := rbac.RequireDBPermission("asset:delete")

	assets := r.Group("/assets")
	assets.Use(auth.ScopeContext(), h.requireVisibleAsset())
	{
		assets.GET("", view, h.List)
		assets.POST("", create, h.Create)
		assets.POST("/import", create, h.ImportAssets)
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
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) CreateCategory(c *gin.Context) {
	var req CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	cat, err := h.service.CreateCategory(c.Request.Context(), req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, cat)
}

func (h *Handler) UpdateCategory(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("cid"))
	if err != nil {
		response.Error(c, apperrors.Param("cid"))
		return
	}
	var req CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	cat, err := h.service.UpdateCategory(c.Request.Context(), id, req.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, cat)
}

func (h *Handler) ImportCategories(c *gin.Context) {
	var req ImportCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}
	result, err := h.service.ImportCategories(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) DeleteCategory(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("cid"))
	if err != nil {
		response.Error(c, apperrors.Param("cid"))
		return
	}
	if err := h.service.DeleteCategory(c.Request.Context(), id); err != nil {
		response.Error(c, err)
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
		Ownership: c.Query("ownership"),
		Sort:      c.Query("sort"),
		Order:     c.Query("order"),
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
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetByID(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	a, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, a)
}

func (h *Handler) Create(c *gin.Context) {
	var req CreateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	a, err := h.service.Create(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, a)
}

func (h *Handler) ImportAssets(c *gin.Context) {
	var req ImportAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if req.Overwrite && !h.rbac.HasDBPermission(c, "asset:edit") {
		response.Error(c, apperrors.Forbidden)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}
	result, err := h.service.ImportAssets(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req UpdateAssetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	a, err := h.service.Update(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, a)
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

func (h *Handler) Assign(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req AssignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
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
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req ActionRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	a, err := h.service.Unassign(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) RepairStart(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req ActionRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	a, err := h.service.RepairStart(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) RepairEnd(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req ActionRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	a, err := h.service.RepairEnd(c.Request.Context(), id, req.Note, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) Outbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req ActionRequest
	if !bindOptionalJSON(c, &req) {
		return
	}
	a, err := h.service.Outbound(c.Request.Context(), id, &req, auth.GetUserID(c))
	if err := h.handleActionError(c, err); err != nil {
		return
	}
	response.OK(c, a)
}

func (h *Handler) ListEvents(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	events, err := h.service.ListEvents(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, events)
}

func (h *Handler) Stats(c *gin.Context) {
	// the report counts our own assets; ?ownership=all adds Didi, client and supplier devices
	ownership := AssetOwnership(c.DefaultQuery("ownership", string(OwnershipCompany)))
	if c.Query("ownership") == "all" {
		ownership = ""
	}
	stats, err := h.service.Stats(c.Request.Context(), ownership)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, stats)
}

func (h *Handler) Snapshot(c *gin.Context) {
	date := c.Query("date")
	if date == "" {
		response.Error(c, apperrors.Param("date"))
		return
	}
	items, err := h.service.Snapshot(c.Request.Context(), date)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) handleActionError(c *gin.Context, err error) error {
	if err != nil {
		response.Error(c, err)
	}
	return err
}

// bindOptionalJSON binds a body that may be left out (an action's note is optional): no body is fine, a body that
// is not JSON of the right shape is answered with the bind error and false.
func bindOptionalJSON(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil && !errors.Is(err, io.EOF) {
		response.BindError(c, err)
		return false
	}
	return true
}

// Every object endpoint uses the same department boundary as the list.
func (h *Handler) requireVisibleAsset() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.Param("id")
		if raw == "" || auth.GetDataScope(c) == "all" {
			c.Next()
			return
		}
		id, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(c, apperrors.Param("id"))
			c.Abort()
			return
		}
		a, err := h.service.GetByID(c.Request.Context(), id)
		if err != nil {
			response.Error(c, err)
			c.Abort()
			return
		}
		visible := false
		if auth.GetDataScope(c) == "own" {
			visible = a.AssignedTo != nil && *a.AssignedTo == auth.GetScopeEmployeeID(c) && *a.AssignedTo > 0
		} else if a.DepartmentID != nil {
			for _, d := range auth.GetScopeDeptIDs(c) {
				if d == *a.DepartmentID {
					visible = true
				}
			}
		}
		if !visible {
			response.Error(c, ErrAssetNotFound)
			c.Abort()
			return
		}
		c.Next()
	}
}

package project

import (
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

// RegisterRoutes registers client and project routes, gated by the
// DB-seeded project:* permission codes.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	h.rbac = rbacMiddleware
	view := rbacMiddleware.RequireDBPermission("project:view")
	create := rbacMiddleware.RequireDBPermission("project:create")
	edit := rbacMiddleware.RequireDBPermission("project:edit")
	del := rbacMiddleware.RequireDBPermission("project:delete")

	clients := r.Group("/clients")
	{
		clients.GET("", view, h.ListClients)
		clients.POST("", create, h.CreateClient)
		clients.POST("/import", create, h.ImportClients)
		clients.GET("/:id", view, h.GetClient)
		clients.PUT("/:id", edit, h.UpdateClient)
		clients.DELETE("/:id", del, h.DeleteClient)
	}

	projects := r.Group("/projects")
	{
		// The headcount in the list follows the request's data scope (see package datascope).
		projects.GET("", auth.ScopeContext(), view, h.ListProjects)
		projects.GET("/options", auth.ScopeContext(), rbacMiddleware.RequireAnyDBPermission("project:view", "allocation:view", "employee:view"), h.ProjectOptions)
		// The entities a project form may be invoiced to: the saved customers already used by a project the caller
		// can see. Whoever may edit a project may pick one without holding any invoice:* permission.
		projects.GET("/invoice-parties", auth.ScopeContext(), view, h.ListInvoicePartyOptions)
		projects.POST("", create, h.CreateProject)
		projects.POST("/import", auth.ScopeContext(), create, h.ImportProjects)
		// Everything about one project goes through the object-level check: a project outside the request's
		// project scope answers 404, reads and writes alike.
		one := projects.Group("/:id", auth.ScopeContext(), h.RequireVisibleProject())
		{
			one.GET("", view, h.GetProject)
			one.PUT("", edit, h.UpdateProject)
			one.DELETE("", del, h.DeleteProject)
			one.PUT("/status", edit, h.ChangeProjectStatus)
			one.GET("/logs", view, h.GetProjectStatusLogs)
			one.GET("/status-logs", view, h.GetProjectStatusLogs)
			one.GET("/attachments", view, h.GetAttachments)
			one.POST("/attachments", edit, h.CreateAttachment)
			one.DELETE("/attachments/:attachment_id", edit, h.DeleteAttachment)
		}
	}
}

// RequireVisibleProject answers 404 for a project the request may not see (see package datascope). It runs
// before the permission check of the route, so an account that may view projects at all gets the same answer
// for someone else's project as for one that does not exist.
func (h *Handler) RequireVisibleProject() gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil || id <= 0 {
			response.Error(c, apperrors.Param("id"))
			c.Abort()
			return
		}
		ok, err := h.service.ProjectInScope(c.Request.Context(), id)
		if err != nil {
			response.Error(c, err)
			c.Abort()
			return
		}
		if !ok {
			response.Error(c, ErrProjectNotFound)
			c.Abort()
			return
		}
		c.Next()
	}
}

// Client handlers

func (h *Handler) CreateClient(c *gin.Context) {
	var req CreateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Name == "" {
		response.Error(c, apperrors.Required("name"))
		return
	}

	client, err := h.service.CreateClient(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, client)
}

func (h *Handler) GetClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	client, err := h.service.GetClient(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, client)
}

func (h *Handler) ListClients(c *gin.Context) {
	filter := &ClientFilter{
		Name:     c.Query("name"),
		Status:   c.Query("status"),
		Sort:     c.Query("sort"),
		Order:    c.Query("order"),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	resp, err := h.service.ListClients(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req UpdateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	client, err := h.service.UpdateClient(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, client)
}

func (h *Handler) ImportClients(c *gin.Context) {
	var req ImportClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}
	result, err := h.service.ImportClients(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) DeleteClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.service.DeleteClient(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Project handlers

func (h *Handler) CreateProject(c *gin.Context) {
	var req CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Name == "" {
		response.Error(c, apperrors.Required("name"))
		return
	}
	if req.ClientID == 0 {
		response.Error(c, apperrors.Required("client_id"))
		return
	}

	changedBy := getUserFromContext(c)
	project, err := h.service.CreateProject(c.Request.Context(), &req, changedBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, project)
}

func (h *Handler) ImportProjects(c *gin.Context) {
	var req ImportProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if len(req.Rows) == 0 {
		response.Error(c, apperrors.ImportNoRows)
		return
	}
	if req.Overwrite && !h.rbac.HasDBPermission(c, "project:edit") {
		response.Error(c, apperrors.Forbidden)
		return
	}
	result, err := h.service.ImportProjects(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	project, err := h.service.GetProject(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, project)
}

func (h *Handler) ListProjects(c *gin.Context) {
	filter := &ProjectFilter{
		Name:     c.Query("name"),
		Code:     c.Query("code"),
		Status:   c.Query("status"),
		Sort:     c.Query("sort"),
		Order:    c.Query("order"),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}
	filter.Page, filter.PageSize = pagination.Normalize(filter.Page, filter.PageSize)

	if clientID := c.Query("client_id"); clientID != "" {
		if id, err := strconv.Atoi(clientID); err == nil {
			filter.ClientID = &id
		}
	}
	if ownerID := c.Query("owner_id"); ownerID != "" {
		if id, err := strconv.Atoi(ownerID); err == nil {
			filter.OwnerID = &id
		}
	}
	// "My projects": whoever is signed in, when they have an employee record.
	if c.Query("mine") == "1" {
		if employeeID := auth.GetEmployeeID(c); employeeID > 0 {
			filter.MineFor = &employeeID
		}
	}
	if pmID := c.Query("project_manager_id"); pmID != "" {
		if id, err := strconv.Atoi(pmID); err == nil {
			filter.ProjectManagerID = &id
		}
	}
	if buID := c.Query("bu_id"); buID != "" {
		if id, err := strconv.Atoi(buID); err == nil {
			filter.BUID = &id
		}
	}

	resp, err := h.service.ListProjects(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

// maxProjectOptions bounds one picker response.
const maxProjectOptions = 5000

// ListInvoicePartyOptions handles GET /projects/invoice-parties (?keyword= searches, ?limit= narrows).
func (h *Handler) ListInvoicePartyOptions(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.ListInvoicePartyOptions(c.Request.Context(), c.Query("keyword"), limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

// ProjectOptions handles GET /projects/options: projects to choose from (?status= narrows, ?name= searches,
// ?limit= bounds), open to whoever has a page that needs to choose one.
func (h *Handler) ProjectOptions(c *gin.Context) {
	filter := &ProjectFilter{Name: c.Query("name"), Status: c.Query("status"), Page: 1, PageSize: 500}
	if limit, err := strconv.Atoi(c.Query("limit")); err == nil && limit > 0 {
		filter.PageSize = limit
	}
	if filter.PageSize > maxProjectOptions {
		filter.PageSize = maxProjectOptions
	}
	resp, err := h.service.ListProjects(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}
	out := make([]*ProjectOption, 0, len(resp.Items))
	for _, p := range resp.Items {
		opt := &ProjectOption{ID: p.ID, Name: p.Name, Code: p.Code, Status: p.Status, ClientID: p.ClientID}
		if p.Client != nil {
			opt.ClientName = p.Client.Name
			if p.Client.ShortName != nil {
				opt.ClientShortName = *p.Client.ShortName
			}
		}
		out = append(out, opt)
	}
	response.OK(c, out)
}

func (h *Handler) UpdateProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	project, err := h.service.UpdateProject(c.Request.Context(), id, &req, getUserFromContext(c))
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, project)
}

func (h *Handler) ChangeProjectStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req ChangeProjectStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Status == "" {
		response.Error(c, apperrors.Required("status"))
		return
	}

	changedBy := getUserFromContext(c)
	err = h.service.ChangeProjectStatus(c.Request.Context(), id, &req, changedBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DeleteProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	err = h.service.DeleteProject(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) GetProjectStatusLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	logs, err := h.service.GetProjectStatusLogs(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, logs)
}

// Attachment handlers

func (h *Handler) CreateAttachment(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	var req CreateAttachmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}

	if req.Name == "" {
		response.Error(c, apperrors.Required("name"))
		return
	}

	uploadedBy := getUserFromContext(c)
	att, err := h.service.CreateAttachment(c.Request.Context(), projectID, &req, uploadedBy)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.Created(c, att)
}

func (h *Handler) GetAttachments(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}

	attachments, err := h.service.GetAttachments(c.Request.Context(), projectID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, attachments)
}

func (h *Handler) DeleteAttachment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("attachment_id"))
	if err != nil {
		response.Error(c, apperrors.Param("attachment_id"))
		return
	}

	err = h.service.DeleteAttachment(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Helpers

func parseIntParam(c *gin.Context, key string, defaultVal int) int {
	val := c.Query(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return i
}

func getUserFromContext(c *gin.Context) string {
	if user, exists := c.Get("user"); exists {
		if u, ok := user.(string); ok {
			return u
		}
	}
	return "system"
}

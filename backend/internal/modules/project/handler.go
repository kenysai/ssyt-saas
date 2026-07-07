package project

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	clients := r.Group("/clients")
	{
		clients.GET("", h.ListClients)
		clients.POST("", h.CreateClient)
		clients.POST("/import", h.ImportClients)
		clients.GET("/:id", h.GetClient)
		clients.PUT("/:id", h.UpdateClient)
		clients.DELETE("/:id", h.DeleteClient)
	}

	projects := r.Group("/projects")
	{
		projects.GET("", h.ListProjects)
		projects.POST("", h.CreateProject)
		projects.POST("/import", h.ImportProjects)
		projects.GET("/:id", h.GetProject)
		projects.PUT("/:id", h.UpdateProject)
		projects.DELETE("/:id", h.DeleteProject)
		projects.PUT("/:id/status", h.ChangeProjectStatus)
		projects.GET("/:id/logs", h.GetProjectStatusLogs)
		projects.GET("/:id/status-logs", h.GetProjectStatusLogs)
		projects.GET("/:id/attachments", h.GetAttachments)
		projects.POST("/:id/attachments", h.CreateAttachment)
		projects.DELETE("/:id/attachments/:attId", h.DeleteAttachment)
	}
}

// Client handlers

func (h *Handler) CreateClient(c *gin.Context) {
	var req CreateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Name == "" {
		response.BadRequest(c, "name is required")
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
		response.BadRequest(c, "invalid id")
		return
	}

	client, err := h.service.GetClient(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "client not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, client)
}

func (h *Handler) ListClients(c *gin.Context) {
	filter := &ClientFilter{
		Name:     c.Query("name"),
		Status:   c.Query("status"),
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}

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
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	client, err := h.service.UpdateClient(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "client not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, client)
}

func (h *Handler) ImportClients(c *gin.Context) {
	var req ImportClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}
	result, err := h.service.ImportClients(c.Request.Context(), &req)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}
	response.OK(c, result)
}

func (h *Handler) DeleteClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteClient(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "client not found" {
			response.NotFound(c, err.Error())
			return
		}
		if err.Error() == "cannot delete client with active projects" {
			response.BadRequest(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

// Project handlers

func (h *Handler) CreateProject(c *gin.Context) {
	var req CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Name == "" {
		response.BadRequest(c, "name is required")
		return
	}
	if req.ClientID == 0 {
		response.BadRequest(c, "client_id is required")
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
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if len(req.Rows) == 0 {
		response.BadRequest(c, "No rows provided")
		return
	}
	result, err := h.service.ImportProjects(c.Request.Context(), &req)
	if err != nil {
		response.InternalError(c, "Import failed")
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	project, err := h.service.GetProject(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "project not found" {
			response.NotFound(c, err.Error())
			return
		}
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
		Page:     parseIntParam(c, "page", 1),
		PageSize: parseIntParam(c, "page_size", 20),
	}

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

	resp, err := h.service.ListProjects(c.Request.Context(), filter)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, resp)
}

func (h *Handler) UpdateProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	project, err := h.service.UpdateProject(c.Request.Context(), id, &req)
	if err != nil {
		if err.Error() == "project not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.OK(c, project)
}

func (h *Handler) ChangeProjectStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	var req ChangeProjectStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Status == "" {
		response.BadRequest(c, "status is required")
		return
	}

	changedBy := getUserFromContext(c)
	err = h.service.ChangeProjectStatus(c.Request.Context(), id, &req, changedBy)
	if err != nil {
		if err.Error() == "project not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) DeleteProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}

	err = h.service.DeleteProject(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "project not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.NoContent(c)
}

func (h *Handler) GetProjectStatusLogs(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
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
		response.BadRequest(c, "invalid project_id")
		return
	}

	var req CreateAttachmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.Name == "" {
		response.BadRequest(c, "name is required")
		return
	}

	uploadedBy := getUserFromContext(c)
	att, err := h.service.CreateAttachment(c.Request.Context(), projectID, &req, uploadedBy)
	if err != nil {
		if err.Error() == "project not found" {
			response.NotFound(c, err.Error())
			return
		}
		response.Error(c, err)
		return
	}

	response.Created(c, att)
}

func (h *Handler) GetAttachments(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid project_id")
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
	id, err := strconv.Atoi(c.Param("attId"))
	if err != nil {
		response.BadRequest(c, "invalid attachment id")
		return
	}

	err = h.service.DeleteAttachment(c.Request.Context(), id)
	if err != nil {
		if err.Error() == "attachment not found" {
			response.NotFound(c, err.Error())
			return
		}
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

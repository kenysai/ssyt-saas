package admin

import (
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	service *Service
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{service: NewService(NewRepository(pool))}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/overview", h.Overview)
	rg.GET("/export", h.Export)
	rg.POST("/import", h.Import)
}

func (h *Handler) Overview(c *gin.Context) {
	domains, err := h.service.Overview(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{
		"domains": domains,
	})
}

func (h *Handler) Export(c *gin.Context) {
	var domains []string
	if raw := strings.TrimSpace(c.Query("domains")); raw != "" {
		domains = strings.Split(raw, ",")
	}
	var tables []string
	if raw := strings.TrimSpace(c.Query("tables")); raw != "" {
		tables = strings.Split(raw, ",")
	}

	result, err := h.service.ExportSelection(c.Request.Context(), domains, tables)
	if err != nil {
		response.Error(c, err)
		return
	}

	// Served as a file download; the standard {success, data} envelope lets
	// the exported file be fed straight back into /admin/import.
	c.Header("Content-Disposition", "attachment; filename=dgt_export.json")
	response.OK(c, result)
}

func (h *Handler) Import(c *gin.Context) {
	var payload struct {
		Data      map[string][]map[string]any `json:"data" binding:"required"`
		Overwrite bool                        `json:"overwrite"`
		Mode      string                      `json:"mode"`
		Domains   []string                    `json:"domains"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BindError(c, err)
		return
	}

	mode, err := resolveImportMode(payload.Mode, payload.Overwrite)
	if err != nil {
		response.Error(c, err)
		return
	}

	stats, err := h.service.ImportWithMode(c.Request.Context(), payload.Data, mode, payload.Domains)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{
		"imported": stats,
		"mode":     mode,
		"message":  "Import completed successfully",
	})
}

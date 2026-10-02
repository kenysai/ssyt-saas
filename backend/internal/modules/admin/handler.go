package admin

import (
	"errors"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Handler struct {
	service *Service
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{service: NewService(NewRepository(pool))}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/export", h.Export)
	rg.POST("/import", h.Import)
}

func (h *Handler) Export(c *gin.Context) {
	result, err := h.service.Export(c.Request.Context())
	if err != nil {
		zap.L().Error("admin export failed", zap.Error(err))
		response.InternalError(c, "Failed to export data")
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
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BadRequest(c, "Invalid payload: "+err.Error())
		return
	}

	stats, err := h.service.Import(c.Request.Context(), payload.Data, payload.Overwrite)
	if err != nil {
		if errors.Is(err, ErrInvalidImport) {
			response.BadRequest(c, err.Error())
			return
		}
		zap.L().Error("admin import failed", zap.Error(err))
		response.InternalError(c, "Import failed: "+err.Error())
		return
	}

	response.OK(c, gin.H{
		"imported": stats,
		"message":  "Import completed successfully",
	})
}

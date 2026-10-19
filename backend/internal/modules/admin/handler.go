package admin

import (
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
	rg.GET("/export", h.Export)
	rg.POST("/import", h.Import)
}

func (h *Handler) Export(c *gin.Context) {
	result, err := h.service.Export(c.Request.Context())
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
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BindError(c, err)
		return
	}

	stats, err := h.service.Import(c.Request.Context(), payload.Data, payload.Overwrite)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{
		"imported": stats,
		"message":  "Import completed successfully",
	})
}

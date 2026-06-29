package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler {
	return &Handler{pool: pool}
}

func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/export", h.Export)
	rg.POST("/import", h.Import)
}

// exportableTables defines the tables to export, in dependency order for import
var exportableTables = []string{
	"departments",
	"employees",
	"employee_departments",
	"projects",
	"project_assignments",
	"clients",
	"employee_client_certifications",
	"employee_project_certifications",
	"position_configs",
	"asset_categories",
	"assets",
	"asset_lifecycle_events",
}

func (h *Handler) Export(c *gin.Context) {
	ctx := c.Request.Context()
	result := make(map[string][]map[string]any)

	for _, table := range exportableTables {
		rows, err := h.pool.Query(ctx, fmt.Sprintf("SELECT * FROM %s ORDER BY id", table))
		if err != nil {
			response.InternalError(c, "Failed to export table: "+table)
			return
		}

		descs := rows.FieldDescriptions()
		var tableRows []map[string]any
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				rows.Close()
				response.InternalError(c, fmt.Sprintf("Failed to read rows from %s: %v", table, err))
				return
			}
			row := make(map[string]any, len(descs))
			for i, fd := range descs {
				row[string(fd.Name)] = vals[i]
			}
			tableRows = append(tableRows, row)
		}
		rows.Close()
		if rows.Err() != nil {
			response.InternalError(c, fmt.Sprintf("Query error on %s: %v", table, rows.Err()))
			return
		}

		if tableRows == nil {
			tableRows = []map[string]any{}
		}
		result[table] = tableRows
	}

	c.Header("Content-Disposition", "attachment; filename=dgt_export.json")
	c.Header("Content-Type", "application/json")
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

func (h *Handler) Import(c *gin.Context) {
	ctx := c.Request.Context()

	var payload struct {
		Data      map[string][]map[string]any `json:"data" binding:"required"`
		Overwrite bool                        `json:"overwrite"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		response.BadRequest(c, "Invalid payload: "+err.Error())
		return
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		response.InternalError(c, "Failed to begin transaction")
		return
	}
	defer tx.Rollback(ctx)

	// Disable FK triggers for the duration of this transaction
	if _, err := tx.Exec(ctx, "SET session_replication_role = replica"); err != nil {
		response.InternalError(c, "Failed to disable FK checks: "+err.Error())
		return
	}

	stats := make(map[string]int)

	// Collect tables that are present in the payload
	var tablesToProcess []string
	for _, table := range exportableTables {
		if rows, ok := payload.Data[table]; ok && len(rows) > 0 {
			tablesToProcess = append(tablesToProcess, table)
		}
	}

	// Truncate all at once in reverse dependency order to avoid FK conflicts
	if payload.Overwrite && len(tablesToProcess) > 0 {
		// Reverse the list so leaf tables are truncated before parent tables
		reversed := make([]string, len(tablesToProcess))
		for i, t := range tablesToProcess {
			reversed[len(tablesToProcess)-1-i] = t
		}
		truncateSQL := fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", strings.Join(reversed, ", "))
		if _, err := tx.Exec(ctx, truncateSQL); err != nil {
			response.InternalError(c, "Failed to truncate tables: "+err.Error())
			return
		}
	}

	for _, table := range exportableTables {
		rows, ok := payload.Data[table]
		if !ok || len(rows) == 0 {
			continue
		}

		for _, row := range rows {
			cols := make([]string, 0, len(row))
			placeholders := make([]string, 0, len(row))
			vals := make([]any, 0, len(row))
			i := 1
			for k, v := range row {
				cols = append(cols, k)
				placeholders = append(placeholders, fmt.Sprintf("$%d", i))
				vals = append(vals, v)
				i++
			}
			query := fmt.Sprintf(
				"INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING",
				table,
				strings.Join(cols, ", "),
				strings.Join(placeholders, ", "),
			)
			if _, err := tx.Exec(ctx, query, vals...); err != nil {
				response.InternalError(c, fmt.Sprintf("Failed to insert into %s: %v", table, err))
				return
			}
		}
		stats[table] = len(rows)
	}

	if err := tx.Commit(ctx); err != nil {
		response.InternalError(c, "Failed to commit transaction")
		return
	}

	// Reset sequences so new inserts don't conflict with imported IDs
	for _, table := range exportableTables {
		if _, ok := payload.Data[table]; ok {
			_, _ = h.pool.Exec(ctx,
				fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s','id'), COALESCE((SELECT MAX(id) FROM %s),1))", table, table),
			)
		}
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"imported": stats,
		"message":  "Import completed successfully",
	}})
}

// ensure json marshaling works for pgx types
var _ = json.Marshal

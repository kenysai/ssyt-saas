package settlement

import (
	"fmt"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/bizdate"
	"github.com/dgt-saas/backend/internal/pkg/response"
)

type Handler struct {
	service *Service
	// rbac answers the one question the routes cannot: whether the caller closes months, or only reads their own.
	rbac *auth.RBACMiddleware
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// RegisterRoutes: reading a settlement and keeping its prices are different jobs (settlement:view / settlement:manage).
func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbacMiddleware *auth.RBACMiddleware) {
	h.rbac = rbacMiddleware
	view := rbacMiddleware.RequireDBPermission("settlement:view")
	manage := rbacMiddleware.RequireDBPermission("settlement:manage")
	g := r.Group("/settlement")
	{
		g.GET("/closed-through", view, h.ClosedThrough)
		g.GET("/rates", view, h.ListRates)
		g.POST("/rates", manage, h.CreateRate)
		g.GET("/months/:month", view, h.GetMonth)
		g.POST("/months/:month/close", manage, h.CloseMonth)
		g.POST("/months/:month/context-correction", manage, h.CorrectContext)
		g.GET("/months/:month/export", view, h.ExportMonth)
	}
}

// GetMonth handles GET /settlement/months/:month
func (h *Handler) GetMonth(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	reach, err := h.reach(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.service.Month(c.Request.Context(), month, reach)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// CloseMonth handles POST /settlement/months/:month/close
func (h *Handler) CloseMonth(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.service.Close(c.Request.Context(), month, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// ExportMonth handles GET /settlement/months/:month/export?format=xlsx|csv: the month as a file, holding what the
// caller may read of it.
func (h *Handler) ExportMonth(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	reach, err := h.reach(c)
	if err != nil {
		response.Error(c, err)
		return
	}
	view, err := h.service.Month(c.Request.Context(), month, reach)
	if err != nil {
		response.Error(c, err)
		return
	}
	data, contentType, ext, err := ExportFile(view, c.DefaultQuery("format", "xlsx"))
	if err != nil {
		response.Error(c, err)
		return
	}
	name := fmt.Sprintf("settlement-%s-%s.%s", month.Format("200601"), bizdate.Today(time.Now()).Format("20060102"), ext)
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, contentType, data)
}

// reach is what the caller may read: everything for whoever closes the months, only the pairs of their own BUs for
// everyone else - a BU leader is never shown another pair's money.
func (h *Handler) reach(c *gin.Context) (Reach, error) {
	if h.rbac == nil || h.rbac.HasDBPermission(c, "settlement:manage") {
		return Reach{All: true}, nil
	}
	bus, err := h.service.BUsOf(c.Request.Context(), auth.GetEmployeeID(c))
	if err != nil {
		return Reach{}, err
	}
	return Reach{BUs: bus}, nil
}

// ClosedThrough handles GET /settlement/closed-through: the latest closed month, so a form can say a change dated
// inside it lands in a later month's settlement instead of this one.
func (h *Handler) ClosedThrough(c *gin.Context) {
	label, err := h.service.ClosedThrough(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, ClosedThroughView{ClosedThrough: label})
}

// ListRates handles GET /settlement/rates
func (h *Handler) ListRates(c *gin.Context) {
	cards, err := h.service.List(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, cards)
}

// CreateRate handles POST /settlement/rates
func (h *Handler) CreateRate(c *gin.Context) {
	var req CreateRateCardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	card, err := h.service.Create(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, card)
}

// CorrectContext explicitly adopts today's organization for a historical correction.
// Frozen lines stay immutable; the next close records the monetary adjustment.
func (h *Handler) CorrectContext(c *gin.Context) {
	month, err := parseMonth(c.Param("month"))
	if err != nil {
		response.Error(c, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	if strings.TrimSpace(req.Reason) == "" {
		response.Error(c, apperrors.Required("reason"))
		return
	}
	if len([]rune(req.Reason)) > 1000 {
		response.Error(c, apperrors.TooLong("reason", 1000))
		return
	}
	if err := h.service.repo.correctContext(c.Request.Context(), month, req.Reason, auth.GetUserID(c)); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

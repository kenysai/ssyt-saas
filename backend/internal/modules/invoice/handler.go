package invoice

import (
	"errors"
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup, rbac *auth.RBACMiddleware) {
	view := rbac.RequireDBPermission("invoice:view")
	create := rbac.RequireDBPermission("invoice:create")
	void := rbac.RequireDBPermission("invoice:void")
	manageSellers := rbac.RequireDBPermission("invoice:manage-sellers")

	sellers := r.Group("/invoice-sellers")
	{
		sellers.GET("", view, h.ListSellers)
		sellers.POST("", manageSellers, h.CreateSeller)
		sellers.PUT("/:id", manageSellers, h.UpdateSeller)
		sellers.DELETE("/:id", manageSellers, h.DeleteSeller)
	}

	invoices := r.Group("/invoices")
	{
		invoices.GET("", view, h.ListInvoices)
		invoices.POST("", create, h.CreateInvoice)
		invoices.GET("/:id", view, h.GetInvoice)
		invoices.GET("/:id/pdf", view, h.DownloadPDF)
		invoices.POST("/:id/void", void, h.VoidInvoice)
	}
}

// writeError maps the module's sentinel errors to HTTP responses; anything else is a 500.
func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrSellerNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrInvoiceNotFound):
		response.NotFound(c, err.Error())
	case errors.Is(err, ErrSellerNameRequired), errors.Is(err, ErrInvalidSuffix), errors.Is(err, ErrFieldTooLong),
		errors.Is(err, ErrInvalidInput):
		response.BadRequest(c, err.Error())
	case errors.Is(err, ErrDeleteDefaultSeller), errors.Is(err, ErrUnsetDefaultSeller), errors.Is(err, ErrInvoiceAlreadyVoid):
		response.Conflict(c, err.Error())
	default:
		response.InternalError(c, err.Error())
	}
}

func (h *Handler) ListSellers(c *gin.Context) {
	items, err := h.service.ListSellers(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) CreateSeller(c *gin.Context) {
	var req SellerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	seller, err := h.service.CreateSeller(c.Request.Context(), &req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Created(c, seller)
}

func (h *Handler) UpdateSeller(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req SellerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	seller, err := h.service.UpdateSeller(c.Request.Context(), id, &req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, seller)
}

func (h *Handler) DeleteSeller(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	if err := h.service.DeleteSeller(c.Request.Context(), id); err != nil {
		writeError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) CreateInvoice(c *gin.Context) {
	var req CreateInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	inv, err := h.service.CreateInvoice(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Created(c, inv)
}

func (h *Handler) ListInvoices(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	out, err := h.service.ListInvoices(c.Request.Context(), &InvoiceFilter{
		Status: c.Query("status"), Keyword: c.Query("keyword"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) GetInvoice(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	inv, err := h.service.GetInvoice(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, inv)
}

func (h *Handler) DownloadPDF(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	data, filename, err := h.service.RenderPDF(c.Request.Context(), id)
	if err != nil {
		writeError(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(200, "application/pdf", data)
}

func (h *Handler) VoidInvoice(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "invalid id")
		return
	}
	var req VoidInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	inv, err := h.service.VoidInvoice(c.Request.Context(), id, req.Reason, auth.GetUserID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	response.OK(c, inv)
}

package invoice

import (
	"strconv"

	"github.com/dgt-saas/backend/internal/modules/auth"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
	manageParties := rbac.RequireDBPermission("invoice:manage-parties")
	// Filing an existing invoice under a project is bookkeeping: whoever may issue an invoice or run a project does it.
	fileUnderProject := rbac.RequireAnyDBPermission("invoice:create", "project:edit")

	sellers := r.Group("/invoice-sellers")
	{
		sellers.GET("", view, h.ListSellers)
		sellers.POST("", manageSellers, h.CreateSeller)
		sellers.PUT("/:id", manageSellers, h.UpdateSeller)
		sellers.DELETE("/:id", manageSellers, h.DeleteSeller)
	}

	// The customers invoices are issued to. Whoever can issue an invoice can add and change them; deleting is for
	// finance and administrators.
	parties := r.Group("/invoice-parties")
	{
		parties.GET("", view, h.ListParties)
		parties.POST("", create, h.CreateParty)
		parties.PUT("/:id", create, h.UpdateParty)
		parties.DELETE("/:id", manageParties, h.DeleteParty)
	}

	invoices := r.Group("/invoices")
	{
		invoices.GET("", view, h.ListInvoices)
		invoices.POST("", create, h.CreateInvoice)
		invoices.GET("/:id", view, h.GetInvoice)
		invoices.GET("/:id/pdf", view, h.DownloadPDF)
		invoices.POST("/:id/void", void, h.VoidInvoice)
		invoices.PUT("/:id/project", auth.ScopeContext(), view, fileUnderProject, h.SetInvoiceProject)
	}
}

func (h *Handler) ListSellers(c *gin.Context) {
	items, err := h.service.ListSellers(c.Request.Context())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) CreateSeller(c *gin.Context) {
	var req SellerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	seller, err := h.service.CreateSeller(c.Request.Context(), &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, seller)
}

func (h *Handler) UpdateSeller(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req SellerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	seller, err := h.service.UpdateSeller(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, seller)
}

func (h *Handler) DeleteSeller(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if err := h.service.DeleteSeller(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) CreateInvoice(c *gin.Context) {
	var req CreateInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	inv, err := h.service.CreateInvoice(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, inv)
}

func (h *Handler) ListInvoices(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	var projectID *int
	if v, err := strconv.Atoi(c.Query("project_id")); err == nil && v > 0 {
		projectID = &v
	}
	out, err := h.service.ListInvoices(c.Request.Context(), &InvoiceFilter{
		Status: c.Query("status"), Keyword: c.Query("keyword"), ProjectID: projectID,
		Sort: c.Query("sort"), Order: c.Query("order"), Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) GetInvoice(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	inv, err := h.service.GetInvoice(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, inv)
}

func (h *Handler) DownloadPDF(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	data, filename, err := h.service.RenderPDF(c.Request.Context(), id)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(200, "application/pdf", data)
}

func (h *Handler) VoidInvoice(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req VoidInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	inv, err := h.service.VoidInvoice(c.Request.Context(), id, req.Reason, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, inv)
}

func (h *Handler) SetInvoiceProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req SetInvoiceProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	inv, err := h.service.SetInvoiceProject(c.Request.Context(), id, req.ProjectID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, inv)
}

func (h *Handler) ListParties(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.ListParties(c.Request.Context(), c.Query("keyword"), limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) CreateParty(c *gin.Context) {
	var req SavedPartyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	p, err := h.service.CreateParty(c.Request.Context(), &req, auth.GetUserID(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, p)
}

func (h *Handler) UpdateParty(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	var req SavedPartyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BindError(c, err)
		return
	}
	p, err := h.service.UpdateParty(c.Request.Context(), id, &req)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, p)
}

func (h *Handler) DeleteParty(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		response.Error(c, apperrors.Param("id"))
		return
	}
	if err := h.service.DeleteParty(c.Request.Context(), id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

package recruit

import (
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// offerIDs reads :id (the candidate) and :oid (the offer).
func offerIDs(c *gin.Context) (candidateID, offerID int, ok bool) {
	if candidateID, ok = pathID(c, "id"); !ok {
		return 0, 0, false
	}
	if offerID, ok = pathID(c, "oid"); !ok {
		return 0, 0, false
	}
	return candidateID, offerID, true
}

// ListOffers handles GET /api/candidates/:id/offers.
func (h *Handler) ListOffers(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	offers, err := h.service.ListOffers(c.Request.Context(), id)
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, offers)
}

// CreateOffer handles POST /api/candidates/:id/offers.
func (h *Handler) CreateOffer(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var in OfferInput
	if !bind(c, &in) {
		return
	}
	o, err := h.service.CreateOffer(c.Request.Context(), actor(c), id, &in)
	if err != nil {
		failOffer(c, err)
		return
	}
	response.Created(c, o)
}

// UpdateOffer handles PUT /api/candidates/:id/offers/:oid.
func (h *Handler) UpdateOffer(c *gin.Context) {
	id, oid, ok := offerIDs(c)
	if !ok {
		return
	}
	var in OfferInput
	if !bind(c, &in) {
		return
	}
	o, err := h.service.UpdateOffer(c.Request.Context(), actor(c), id, oid, &in)
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, o)
}

// DeleteOffer handles DELETE /api/candidates/:id/offers/:oid.
func (h *Handler) DeleteOffer(c *gin.Context) {
	id, oid, ok := offerIDs(c)
	if !ok {
		return
	}
	if err := h.service.DeleteOffer(c.Request.Context(), id, oid); err != nil {
		failOffer(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// offerAction runs one of the state changes that take no body and answer with the offer.
func (h *Handler) offerAction(c *gin.Context, do func(id, oid int) (*Offer, error)) {
	id, oid, ok := offerIDs(c)
	if !ok {
		return
	}
	o, err := do(id, oid)
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, o)
}

// SendOffer handles POST /api/candidates/:id/offers/:oid/send.
func (h *Handler) SendOffer(c *gin.Context) {
	h.offerAction(c, func(id, oid int) (*Offer, error) { return h.service.SendOffer(c.Request.Context(), actor(c), id, oid) })
}

// AcceptOffer handles POST /api/candidates/:id/offers/:oid/accept.
func (h *Handler) AcceptOffer(c *gin.Context) {
	h.offerAction(c, func(id, oid int) (*Offer, error) {
		return h.service.AcceptOffer(c.Request.Context(), actor(c), id, oid)
	})
}

// WithdrawOffer handles POST /api/candidates/:id/offers/:oid/withdraw.
func (h *Handler) WithdrawOffer(c *gin.Context) {
	h.offerAction(c, func(id, oid int) (*Offer, error) {
		return h.service.WithdrawOffer(c.Request.Context(), actor(c), id, oid)
	})
}

// RejectOffer handles POST /api/candidates/:id/offers/:oid/reject.
func (h *Handler) RejectOffer(c *gin.Context) {
	var req RejectOfferRequest
	if c.Request.ContentLength != 0 && !bind(c, &req) {
		return
	}
	h.offerAction(c, func(id, oid int) (*Offer, error) {
		return h.service.RejectOffer(c.Request.Context(), actor(c), id, oid, &req)
	})
}

// GenerateOfferLink handles POST /api/candidates/:id/offers/:oid/generate-link.
func (h *Handler) GenerateOfferLink(c *gin.Context) {
	id, oid, ok := offerIDs(c)
	if !ok {
		return
	}
	link, err := h.service.GenerateOfferLink(c.Request.Context(), id, oid)
	if err != nil {
		failOffer(c, err)
		return
	}
	response.OK(c, link)
}

package wecom

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const callbackMaxBodyBytes = 1 << 20 // 1MB

// approvalCallbackProcessor is satisfied by *ApprovalService.
type approvalCallbackProcessor interface {
	HandleCallback(ctx context.Context, req *ApprovalCallbackRequest) error
}

// contactChangeProcessor is satisfied by *OrgSyncService. Its create/update
// paths only stage changes into the pending-change review queue.
type contactChangeProcessor interface {
	HandleDepartmentCallback(ctx context.Context, deptID int, changeType string) error
	HandleEmployeeCallback(ctx context.Context, wxUserID string, changeType string) error
}

// CallbackHandler serves the public WeCom "接收消息与事件" callback URL. It is
// not behind JWT: authenticity comes from msg_signature + AES decryption +
// receiveid (corp id) check.
type CallbackHandler struct {
	crypto    *CallbackCrypto
	approvals approvalCallbackProcessor
	contacts  contactChangeProcessor
	log       *zap.Logger
}

func NewCallbackHandler(crypto *CallbackCrypto, approvals approvalCallbackProcessor, contacts contactChangeProcessor) *CallbackHandler {
	return &CallbackHandler{crypto: crypto, approvals: approvals, contacts: contacts, log: zap.L()}
}

// RegisterPublicRoutes registers GET/POST /wecom/callback on a public group.
func (h *CallbackHandler) RegisterPublicRoutes(r gin.IRouter) {
	r.GET("/wecom/callback", h.VerifyURL)
	r.POST("/wecom/callback", h.ReceiveEvent)
}

// VerifyURL handles the console's URL verification: verify the signature over
// echostr, decrypt it and echo the plaintext back.
func (h *CallbackHandler) VerifyURL(c *gin.Context) {
	msg, err := h.crypto.VerifyAndDecrypt(
		c.Query("msg_signature"), c.Query("timestamp"), c.Query("nonce"), c.Query("echostr"),
	)
	if err != nil {
		h.reject(c, "url verification", err)
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", msg)
}

type callbackEnvelope struct {
	Encrypt string `xml:"Encrypt"`
}

// callbackMessage is the decrypted event XML. Only fields we route on are mapped.
type callbackMessage struct {
	MsgType    string `xml:"MsgType"`
	Event      string `xml:"Event"`
	CreateTime int64  `xml:"CreateTime"`

	// sys_approval_change
	ApprovalInfo struct {
		SpNo     string `xml:"SpNo"`
		SpStatus int    `xml:"SpStatus"`
	} `xml:"ApprovalInfo"`

	// change_contact
	ChangeType string `xml:"ChangeType"`
	UserID     string `xml:"UserID"`
	NewUserID  string `xml:"NewUserID"`
	PartyID    int    `xml:"Id"`
}

// ReceiveEvent handles event pushes. Responds "success" when the event was
// handled or intentionally ignored; responds 5xx on internal failure so WeCom
// retries (handlers are idempotent).
func (h *CallbackHandler) ReceiveEvent(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, callbackMaxBodyBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		h.log.Warn("wecom callback: read body failed", zap.Error(err))
		response.BadRequest(c, "invalid body")
		return
	}

	var env callbackEnvelope
	if err := xml.Unmarshal(body, &env); err != nil || env.Encrypt == "" {
		h.log.Warn("wecom callback: invalid envelope", zap.Error(err))
		response.BadRequest(c, "invalid body")
		return
	}

	plain, err := h.crypto.VerifyAndDecrypt(
		c.Query("msg_signature"), c.Query("timestamp"), c.Query("nonce"), env.Encrypt,
	)
	if err != nil {
		h.reject(c, "event", err)
		return
	}

	var msg callbackMessage
	if err := xml.Unmarshal(plain, &msg); err != nil {
		// Authentic but unparsable: retrying won't help.
		h.log.Warn("wecom callback: invalid message xml", zap.Error(err))
		c.String(http.StatusOK, "success")
		return
	}

	if err := h.dispatch(c.Request.Context(), &msg); err != nil {
		h.log.Error("wecom callback: handling failed",
			zap.String("event", msg.Event), zap.String("change_type", msg.ChangeType), zap.Error(err))
		response.InternalError(c, "callback handling failed")
		return
	}
	c.String(http.StatusOK, "success")
}

func (h *CallbackHandler) dispatch(ctx context.Context, msg *callbackMessage) error {
	if msg.MsgType != "event" {
		h.log.Info("wecom callback: ignoring non-event message", zap.String("msg_type", msg.MsgType))
		return nil
	}

	switch msg.Event {
	case "sys_approval_change":
		return h.handleApproval(ctx, msg)
	case "change_contact":
		return h.handleContact(ctx, msg)
	default:
		h.log.Info("wecom callback: ignoring unhandled event", zap.String("event", msg.Event))
		return nil
	}
}

func (h *CallbackHandler) handleApproval(ctx context.Context, msg *callbackMessage) error {
	info := msg.ApprovalInfo
	if info.SpNo == "" {
		h.log.Warn("wecom callback: sys_approval_change without SpNo")
		return nil
	}
	err := h.approvals.HandleCallback(ctx, &ApprovalCallbackRequest{
		SpNo:      info.SpNo,
		SpStatus:  info.SpStatus,
		Timestamp: msg.CreateTime,
	})
	switch {
	case errors.Is(err, ErrApprovalNotFound):
		// Approvals not initiated by this system also fire this event.
		h.log.Info("wecom callback: approval not tracked locally", zap.String("sp_no", info.SpNo))
		return nil
	case errors.Is(err, ErrUnknownApprovalStatus):
		h.log.Warn("wecom callback: unmapped approval status",
			zap.String("sp_no", info.SpNo), zap.Int("sp_status", info.SpStatus))
		return nil
	}
	return err
}

// handleContact stages create/update changes into the pending-change review
// queue. Deletions are only logged: the existing delete paths write live data
// directly (bypassing review), so they are left to manual sync.
func (h *CallbackHandler) handleContact(ctx context.Context, msg *callbackMessage) error {
	switch msg.ChangeType {
	case "create_party", "update_party":
		if msg.PartyID == 0 {
			return nil
		}
		changeType := "create"
		if msg.ChangeType == "update_party" {
			changeType = "update"
		}
		return h.contacts.HandleDepartmentCallback(ctx, msg.PartyID, changeType)
	case "create_user", "update_user":
		userID := msg.UserID
		if msg.NewUserID != "" {
			userID = msg.NewUserID
		}
		if userID == "" {
			return nil
		}
		changeType := "create"
		if msg.ChangeType == "update_user" {
			changeType = "update"
		}
		return h.contacts.HandleEmployeeCallback(ctx, userID, changeType)
	default:
		h.log.Info("wecom callback: contact change not auto-staged",
			zap.String("change_type", msg.ChangeType),
			zap.String("user_id", msg.UserID), zap.Int("party_id", msg.PartyID))
		return nil
	}
}

func (h *CallbackHandler) reject(c *gin.Context, stage string, err error) {
	h.log.Warn("wecom callback: rejected", zap.String("stage", stage), zap.String("client_ip", c.ClientIP()), zap.Error(err))
	if errors.Is(err, ErrCallbackInvalidSignature) || errors.Is(err, ErrCallbackReceiverMismatch) {
		response.Forbidden(c, "invalid callback")
		return
	}
	response.BadRequest(c, "invalid callback")
}

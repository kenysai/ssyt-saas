package wecom

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/audit"
	apperrors "github.com/dgt-saas/backend/internal/pkg/errors"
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
		response.Error(c, ErrCallbackInvalid)
		return
	}

	var env callbackEnvelope
	if err := xml.Unmarshal(body, &env); err != nil || env.Encrypt == "" {
		h.log.Warn("wecom callback: invalid envelope", zap.Error(err))
		response.Error(c, ErrCallbackInvalid)
		return
	}

	plain, err := h.crypto.VerifyAndDecrypt(
		c.Query("msg_signature"), c.Query("timestamp"), c.Query("nonce"), env.Encrypt,
	)
	if err != nil {
		h.reject(c, "event", err)
		return
	}
	audit.Authentic(c) // signed by WeCom: a failure from here on is recorded as it is, not merged

	var msg callbackMessage
	if err := xml.Unmarshal(plain, &msg); err != nil {
		// Authentic but unparsable: retrying won't help.
		h.log.Warn("wecom callback: invalid message xml", zap.Error(err))
		c.String(http.StatusOK, "success")
		return
	}

	changed, err := h.dispatch(c.Request.Context(), &msg)
	if changed || err != nil {
		annotateCallback(c, &msg) // the audit trail records a delivery that changed something or failed
	}
	if err != nil {
		h.log.Error("wecom callback: handling failed",
			zap.String("event", msg.Event), zap.String("change_type", msg.ChangeType), zap.Error(err))
		response.Error(c, apperrors.Internal)
		return
	}
	c.String(http.StatusOK, "success")
}

// annotateCallback says in the audit event what the delivery was about. The WeCom user id is an account name in
// the enterprise directory, not personal data of the kind the trail must not hold.
func annotateCallback(c *gin.Context, msg *callbackMessage) {
	summary := "wecom " + msg.Event
	audit.Detail(c, "event", msg.Event)
	if msg.ChangeType != "" {
		summary += " " + msg.ChangeType
		audit.Detail(c, "change_type", msg.ChangeType)
	}
	if msg.ApprovalInfo.SpNo != "" {
		audit.Detail(c, "sp_no", msg.ApprovalInfo.SpNo)
		audit.Detail(c, "sp_status", msg.ApprovalInfo.SpStatus)
	}
	if msg.PartyID != 0 {
		audit.Detail(c, "party_id", msg.PartyID)
	}
	if uid := contactUserID(msg); uid != "" {
		audit.Detail(c, "wecom_user_id", uid)
	}
	audit.SetSummary(c, summary)
}

// dispatch handles an event. changed reports whether it was handed to a service that changes data (an approval
// status, a staged contact change), as opposed to being ignored.
func (h *CallbackHandler) dispatch(ctx context.Context, msg *callbackMessage) (changed bool, err error) {
	if msg.MsgType != "event" {
		h.log.Info("wecom callback: ignoring non-event message", zap.String("msg_type", msg.MsgType))
		return false, nil
	}

	switch msg.Event {
	case "sys_approval_change":
		return h.handleApproval(ctx, msg)
	case "change_contact":
		return h.handleContact(ctx, msg)
	default:
		h.log.Info("wecom callback: ignoring unhandled event", zap.String("event", msg.Event))
		return false, nil
	}
}

func (h *CallbackHandler) handleApproval(ctx context.Context, msg *callbackMessage) (bool, error) {
	info := msg.ApprovalInfo
	if info.SpNo == "" {
		h.log.Warn("wecom callback: sys_approval_change without SpNo")
		return false, nil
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
		return false, nil
	case errors.Is(err, ErrUnknownApprovalStatus):
		h.log.Warn("wecom callback: unmapped approval status",
			zap.String("sp_no", info.SpNo), zap.Int("sp_status", info.SpStatus))
		return false, nil
	}
	return err == nil, err
}

// contactUserID is the user a change_contact event is about (the new id when it was renamed).
func contactUserID(msg *callbackMessage) string {
	if msg.NewUserID != "" {
		return msg.NewUserID
	}
	return msg.UserID
}

// handleContact stages create/update changes into the pending-change review
// queue. Deletions are only logged: the existing delete paths write live data
// directly (bypassing review), so they are left to manual sync.
func (h *CallbackHandler) handleContact(ctx context.Context, msg *callbackMessage) (bool, error) {
	switch msg.ChangeType {
	case "create_party", "update_party":
		if msg.PartyID == 0 {
			return false, nil
		}
		changeType := "create"
		if msg.ChangeType == "update_party" {
			changeType = "update"
		}
		err := h.contacts.HandleDepartmentCallback(ctx, msg.PartyID, changeType)
		return err == nil, err
	case "create_user", "update_user":
		userID := contactUserID(msg)
		if userID == "" {
			return false, nil
		}
		changeType := "create"
		if msg.ChangeType == "update_user" {
			changeType = "update"
		}
		err := h.contacts.HandleEmployeeCallback(ctx, userID, changeType)
		return err == nil, err
	default:
		h.log.Info("wecom callback: contact change not auto-staged",
			zap.String("change_type", msg.ChangeType),
			zap.String("user_id", msg.UserID), zap.Int("party_id", msg.PartyID))
		return false, nil
	}
}

func (h *CallbackHandler) reject(c *gin.Context, stage string, err error) {
	h.log.Warn("wecom callback: rejected", zap.String("stage", stage), zap.String("client_ip", c.ClientIP()), zap.Error(err))
	if errors.Is(err, ErrCallbackInvalidSignature) || errors.Is(err, ErrCallbackReceiverMismatch) {
		response.Error(c, ErrCallbackRejected)
		return
	}
	response.Error(c, ErrCallbackInvalid)
}

package recruit

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/dgt-saas/backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Business errors of offers and of the public offer link. They are merged into errorSpecs in init() so the
// milestones that add errors do not edit the same table.
var (
	ErrOfferNotFound             = errors.New("Offer 不存在")
	ErrOfferPool                 = errors.New("该候选人在储备人才库中，请先从储备库激活到岗位")
	ErrOfferCompanyRequired      = errors.New("请选择签发公司")
	ErrOfferCompanyInactive      = errors.New("所选公司已停用或不存在，无法创建 Offer")
	ErrOfferCompanyInactiveEdit  = errors.New("只能选择启用的公司")
	ErrOfferCompanyInactiveSend  = errors.New("签发公司已停用或不存在，无法发送 Offer")
	ErrOfferWorkplaceInvalid     = errors.New("所选办公基地已停用或不存在")
	ErrOfferNotDraftEdit         = errors.New("只能编辑草稿状态的 Offer")
	ErrOfferNotDraftDelete       = errors.New("只有草稿可以删除")
	ErrOfferSendConflict         = errors.New("Offer 已被发送或状态已变化，请刷新后重试")
	ErrOfferLinkNotSent          = errors.New("只有已发出的 Offer 可以生成链接")
	ErrOfferPhoneUnusable        = errors.New("候选人手机号不是 11 位手机号，无法生成验证链接，请先修正手机号")
	ErrOfferAcceptNotSent        = errors.New("只有已发出的 Offer 可以标记接受")
	ErrOfferRejectNotSent        = errors.New("只有已发出的 Offer 可以标记拒绝")
	ErrOfferRejectReasonRequired = errors.New("勾选「移入淘汰」时必须填写拒绝原因")
	ErrOfferWithdrawNotAllowed   = errors.New("只有草稿或已发出的 Offer 可以撤回")
	ErrOfferVoidNotAccepted      = errors.New("只有已接受的 Offer 可以作废")
	ErrOfferLinkInvalid          = errors.New("链接无效")
	ErrOfferLinkExpired          = errors.New("链接已过期，请联系 HR 重新生成")
	ErrOfferLinkWithdrawn        = errors.New("该 Offer 已被撤回，请联系 HR")
	ErrOfferLinkUnavailable      = errors.New("该 Offer 已不可操作")
	ErrOfferLinkNotAcceptable    = errors.New("该 Offer 当前状态不可接受")
	ErrOfferLinkNotDeclinable    = errors.New("该 Offer 当前状态不可操作")
	ErrOfferPhone4Invalid        = errors.New("请输入4位数字")
	ErrOfferLinkTooMany          = errors.New("尝试过于频繁，请稍后再试")
	ErrOfferLinkLocked           = errors.New("验证次数过多，请联系 HR 重新生成链接")
	ErrOfferPhoneIncomplete      = errors.New("候选人手机信息不完整，请联系 HR")
	ErrOfferPhoneMismatch        = errors.New("手机号中间4位不正确")
	ErrOfferSignatureTooLarge    = errors.New("签名图片太大")
	ErrOfferSignatureInvalid     = errors.New("请先在签名区域手写您的签名")
	ErrOfferBodyTooLarge         = errors.New("提交的内容太大")
	ErrOfferCandidateUnavailable = errors.New("该候选人已在储备人才库中，Offer 暂不能操作，请先将候选人激活到岗位")
	ErrPoolHasOpenOffer          = errors.New("该候选人有已发出的 Offer，请先撤回或处理 Offer，再移入储备人才库")
)

var offerErrorSpecs = map[error]errorSpec{
	ErrOfferNotFound:             {http.StatusNotFound, "RECRUIT_OFFER_NOT_FOUND"},
	ErrOfferPool:                 {http.StatusBadRequest, "RECRUIT_OFFER_POOL"},
	ErrOfferCompanyRequired:      {http.StatusBadRequest, "RECRUIT_OFFER_COMPANY_REQUIRED"},
	ErrOfferCompanyInactive:      {http.StatusConflict, "RECRUIT_OFFER_COMPANY_INACTIVE"},
	ErrOfferCompanyInactiveEdit:  {http.StatusConflict, "RECRUIT_OFFER_COMPANY_INACTIVE_EDIT"},
	ErrOfferCompanyInactiveSend:  {http.StatusConflict, "RECRUIT_OFFER_COMPANY_INACTIVE_SEND"},
	ErrOfferWorkplaceInvalid:     {http.StatusBadRequest, "RECRUIT_OFFER_WORKPLACE_INVALID"},
	ErrOfferNotDraftEdit:         {http.StatusBadRequest, "RECRUIT_OFFER_NOT_DRAFT_EDIT"},
	ErrOfferNotDraftDelete:       {http.StatusBadRequest, "RECRUIT_OFFER_NOT_DRAFT_DELETE"},
	ErrOfferSendConflict:         {http.StatusConflict, "RECRUIT_OFFER_SEND_CONFLICT"},
	ErrOfferLinkNotSent:          {http.StatusBadRequest, "RECRUIT_OFFER_LINK_NOT_SENT"},
	ErrOfferPhoneUnusable:        {http.StatusConflict, "RECRUIT_OFFER_PHONE_UNUSABLE"},
	ErrOfferAcceptNotSent:        {http.StatusBadRequest, "RECRUIT_OFFER_ACCEPT_NOT_SENT"},
	ErrOfferRejectNotSent:        {http.StatusBadRequest, "RECRUIT_OFFER_REJECT_NOT_SENT"},
	ErrOfferRejectReasonRequired: {http.StatusBadRequest, "RECRUIT_OFFER_REJECT_REASON_REQUIRED"},
	ErrOfferWithdrawNotAllowed:   {http.StatusBadRequest, "RECRUIT_OFFER_WITHDRAW_NOT_ALLOWED"},
	ErrOfferVoidNotAccepted:      {http.StatusBadRequest, "RECRUIT_OFFER_VOID_NOT_ACCEPTED"},
	ErrOfferLinkInvalid:          {http.StatusNotFound, "RECRUIT_OFFER_LINK_INVALID"},
	ErrOfferLinkExpired:          {http.StatusGone, "RECRUIT_OFFER_LINK_EXPIRED"},
	ErrOfferLinkWithdrawn:        {http.StatusConflict, "RECRUIT_OFFER_LINK_WITHDRAWN"},
	ErrOfferLinkUnavailable:      {http.StatusConflict, "RECRUIT_OFFER_LINK_UNAVAILABLE"},
	ErrOfferLinkNotAcceptable:    {http.StatusConflict, "RECRUIT_OFFER_LINK_NOT_ACCEPTABLE"},
	ErrOfferLinkNotDeclinable:    {http.StatusConflict, "RECRUIT_OFFER_LINK_NOT_DECLINABLE"},
	ErrOfferPhone4Invalid:        {http.StatusBadRequest, "RECRUIT_OFFER_PHONE4_INVALID"},
	ErrOfferLinkTooMany:          {http.StatusTooManyRequests, "RECRUIT_OFFER_LINK_TOO_MANY"},
	ErrOfferLinkLocked:           {http.StatusTooManyRequests, "RECRUIT_OFFER_LINK_LOCKED"},
	ErrOfferPhoneIncomplete:      {http.StatusBadRequest, "RECRUIT_OFFER_PHONE_INCOMPLETE"},
	// 403, not 401: the frontend's client answers a 401 by refreshing the token and going to the sign-in page.
	ErrOfferPhoneMismatch:        {http.StatusForbidden, "RECRUIT_OFFER_PHONE_MISMATCH"},
	ErrOfferSignatureTooLarge:    {http.StatusBadRequest, "RECRUIT_OFFER_SIGNATURE_TOO_LARGE"},
	ErrOfferSignatureInvalid:     {http.StatusBadRequest, "RECRUIT_OFFER_SIGNATURE_INVALID"},
	ErrOfferBodyTooLarge:         {http.StatusRequestEntityTooLarge, "RECRUIT_OFFER_BODY_TOO_LARGE"},
	ErrOfferCandidateUnavailable: {http.StatusConflict, "RECRUIT_OFFER_CANDIDATE_UNAVAILABLE"},
	ErrPoolHasOpenOffer:          {http.StatusConflict, "RECRUIT_POOL_HAS_OPEN_OFFER"},
}

func init() {
	for err, spec := range offerErrorSpecs {
		if _, dup := errorSpecs[err]; dup {
			panic("recruit: error registered twice: " + err.Error())
		}
		errorSpecs[err] = spec
	}
}

// detailedError is a sentinel together with the details that go into the answer (error.details), and a message
// that names them. Is() matches the sentinel.
type detailedError struct {
	Err     error
	Message string
	Details map[string]any
}

func (e *detailedError) Error() string { return e.Message }
func (e *detailedError) Unwrap() error { return e.Err }

// phoneMismatch is the wrong-guess answer: how many tries are left.
func phoneMismatch(remaining int) error {
	return &detailedError{
		Err:     ErrOfferPhoneMismatch,
		Message: fmt.Sprintf("手机号中间4位不正确，还可尝试 %d 次", remaining),
		Details: map[string]any{"remaining": remaining},
	}
}

// signatureTooLarge says how big a signature may be.
func signatureTooLarge(maxKB int) error {
	return &detailedError{
		Err:     ErrOfferSignatureTooLarge,
		Message: fmt.Sprintf("签名图片不能超过 %d KB", maxKB),
		Details: map[string]any{"max_kb": maxKB},
	}
}

// failOffer is fail() for the offer endpoints: a detailedError answers with its details, everything else goes
// through fail(), so a database or other internal error is logged and never reaches the client.
func failOffer(c *gin.Context, err error) {
	var de *detailedError
	if errors.As(err, &de) {
		if spec, ok := errorSpecs[de.Err]; ok {
			response.Fail(c, spec.status, spec.code, de.Message, de.Details)
			return
		}
	}
	fail(c, err)
}

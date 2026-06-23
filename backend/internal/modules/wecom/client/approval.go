package client

import (
	"context"
)

// ApprovalTemplate represents an approval template
type ApprovalTemplate struct {
	TemplateID string `json:"template_id"`
	Title      string `json:"title"`
}

// ApprovalTemplateListResponse represents list of approval templates
type ApprovalTemplateListResponse struct {
	APIResponse
	Template []ApprovalTemplate `json:"template"`
}

// GetApprovalTemplateList gets approval templates
func (c *Client) GetApprovalTemplateList(ctx context.Context) (*ApprovalTemplateListResponse, error) {
	var result ApprovalTemplateListResponse
	err := c.Post(ctx, "/oa/gettemplatedetail", map[string]string{}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ApprovalApplyRequest represents an approval application request
type ApprovalApplyRequest struct {
	CreatorUserID string           `json:"creator_userid"`
	TemplateID    string           `json:"template_id"`
	UseTemplate   bool             `json:"use_template"`
	ApplyData     ApprovalApplyData `json:"apply_data"`
	Summary       []ApprovalSummary `json:"summary,omitempty"`
}

// ApprovalApplyData contains approval form data
type ApprovalApplyData struct {
	Contents []ApprovalContent `json:"contents"`
}

// ApprovalContent represents a form field content
type ApprovalContent struct {
	Control    string              `json:"control"`     // Control type: Text, Number, Money, Date, Selector, Contacts, File, Table, Attachment, Location, RelatedApproval, Tip
	ID         string              `json:"id"`          // Field ID
	Title      []ApprovalTextItem  `json:"title"`       // Field title
	Value      ApprovalValue       `json:"value"`       // Field value
}

// ApprovalTextItem represents text content
type ApprovalTextItem struct {
	Text string `json:"text"`
	Lang string `json:"lang,omitempty"` // zh_CN, en
}

// ApprovalValue represents field value (structure varies by control type)
type ApprovalValue interface{}

// ApprovalSummary represents approval summary info
type ApprovalSummary struct {
	SummaryInfo []ApprovalTextItem `json:"summary_info"`
}

// ApprovalApplyResponse represents approval application response
type ApprovalApplyResponse struct {
	APIResponse
	SpNo string `json:"sp_no"` // Approval number
}

// ApplyApproval creates an approval application
func (c *Client) ApplyApproval(ctx context.Context, req *ApprovalApplyRequest) (*ApprovalApplyResponse, error) {
	var result ApprovalApplyResponse
	err := c.Post(ctx, "/oa/createapproval", req, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ApprovalDetailRequest represents approval detail request
type ApprovalDetailRequest struct {
	SpNo string `json:"sp_no"`
}

// ApprovalDetailResponse represents approval detail
type ApprovalDetailResponse struct {
	APIResponse
	Info ApprovalInfo `json:"info"`
}

// ApprovalInfo contains approval information
type ApprovalInfo struct {
	SpNo       string          `json:"sp_no"`
	SpName     string          `json:"sp_name"`
	SpCode     string          `json:"sp_code"`
	SpStatus   int             `json:"sp_status"` // 1=pending, 2=approved, 3=rejected, 4=canceled
	SpForm     ApprovalForm    `json:"apply_data"`
	Creator    ApprovalUser    `json:"creator"`
	SpRecord   []ApprovalRecord `json:"sp_record"`
	NotifyType int             `json:"notify_type"`
}

// ApprovalForm represents approval form data
type ApprovalForm struct {
	Contents []ApprovalContent `json:"contents"`
}

// ApprovalUser represents a user in approval
type ApprovalUser struct {
	UserID string `json:"userid"`
	Name   string `json:"name"`
}

// ApprovalRecord represents approval process record
type ApprovalRecord struct {
	SpStatus int             `json:"sp_status"`
	Approver ApprovalUser    `json:"approver"`
	SpOp     int             `json:"sp_op"`      // 1=approve, 2=reject, 3=redirect
	SpTxt    ApprovalTextItem `json:"sp_txt"`
}

// GetApprovalDetail gets approval detail by sp_no
func (c *Client) GetApprovalDetail(ctx context.Context, spNo string) (*ApprovalDetailResponse, error) {
	var result ApprovalDetailResponse
	err := c.Post(ctx, "/oa/getapprovaldetail", &ApprovalDetailRequest{SpNo: spNo}, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}
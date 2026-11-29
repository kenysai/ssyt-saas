package wecom

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/dgt-saas/backend/internal/modules/wecom/client"
	"go.uber.org/zap"
)

// What happened to one employee in an apply request.
const (
	OutboundApplied = "applied" // written to WeCom (a create also linked the local record)
	OutboundFailed  = "failed"  // WeCom refused the write
	OutboundRefused = "refused" // a preview problem has to be solved first; WeCom was not called
	OutboundSkipped = "skipped" // nothing to do for this employee
)

// OutboundApplyItem is the outcome for one employee.
type OutboundApplyItem struct {
	EmployeeID  int    `json:"employee_id"`
	EmployeeNo  string `json:"employee_no"`
	Action      string `json:"action"`
	Status      string `json:"status"`
	WeComUserID string `json:"wecom_userid"`
	Message     string `json:"message"`
}

// OutboundApplyResult is the outcome of one apply request. A refused or failed employee does not stop the others.
type OutboundApplyResult struct {
	Applied int                 `json:"applied"`
	Failed  int                 `json:"failed"`
	Refused int                 `json:"refused"`
	Skipped int                 `json:"skipped"`
	Results []OutboundApplyItem `json:"results"`
}

// ApplyEmployees writes the selected employees into the WeCom address book. The diff is recomputed first, so a page
// that has been open for a while cannot make the push write stale values; then each employee is written on its own,
// and one failure leaves the others alone.
func (s *OutboundService) ApplyEmployees(ctx context.Context, employeeIDs []int) (*OutboundApplyResult, error) {
	if len(employeeIDs) == 0 {
		return nil, ErrOutboundNoSelection
	}
	preview, locals, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	localByID := make(map[int]OutboundEmployee, len(locals))
	for _, local := range locals {
		localByID[local.ID] = local
	}
	// A repeated id would be reported twice; the page may send overlapping batches.
	selected := make(map[int]bool, len(employeeIDs))
	ids := make([]int, 0, len(employeeIDs))
	for _, id := range employeeIDs {
		if selected[id] {
			continue
		}
		selected[id] = true
		ids = append(ids, id)
	}

	result := &OutboundApplyResult{Results: make([]OutboundApplyItem, 0, len(employeeIDs))}
	handled := make(map[int]bool, len(preview.Items))
	for _, item := range preview.Items {
		if !selected[item.EmployeeID] {
			continue
		}
		handled[item.EmployeeID] = true
		res := s.applyItem(ctx, item, localByID[item.EmployeeID])
		result.add(res)
	}
	// Employees the fresh preview found nothing to do for: unchanged, not started yet, or not in the synced company.
	for _, id := range ids {
		if handled[id] {
			continue
		}
		local, ok := localByID[id]
		result.add(OutboundApplyItem{
			EmployeeID: id,
			EmployeeNo: local.EmployeeNo,
			Action:     "",
			Status:     OutboundSkipped,
			Message:    skipReason(local, ok),
		})
	}
	return result, nil
}

func (r *OutboundApplyResult) add(item OutboundApplyItem) {
	switch item.Status {
	case OutboundApplied:
		r.Applied++
	case OutboundFailed:
		r.Failed++
	case OutboundRefused:
		r.Refused++
	default:
		r.Skipped++
	}
	r.Results = append(r.Results, item)
}

func skipReason(local OutboundEmployee, known bool) string {
	switch {
	case !known:
		return "不在已同步公司的员工范围内"
	case local.Status == "pending":
		return "尚未入职，暂不推送"
	}
	return "无需变更"
}

// applyItem writes one employee. It refuses what the preview flagged (a member without a mapped department would land
// nowhere, a duplicate userid would take over another member) and never writes on an archive: WeCom has no way to
// disable a member, so that decision belongs to the archive step.
func (s *OutboundService) applyItem(ctx context.Context, item OutboundItem, local OutboundEmployee) OutboundApplyItem {
	res := OutboundApplyItem{
		EmployeeID:  item.EmployeeID,
		EmployeeNo:  item.EmployeeNo,
		Action:      item.Action,
		WeComUserID: item.WeComUserID,
	}
	if item.Action != OutboundCreate && item.Action != OutboundUpdate {
		res.Status = OutboundRefused
		res.Message = "归档尚未实现：企业微信没有停用成员的接口，需先决定归档部门或改用删除"
		return res
	}
	if len(item.Problems) > 0 {
		res.Status = OutboundRefused
		res.Message = strings.Join(item.Problems, "；")
		return res
	}
	if s.writer == nil {
		res.Status = OutboundFailed
		res.Message = "没有配置通讯录同步 secret（WECOM_CONTACTS_SECRET），不能写入企业微信"
		return res
	}

	switch item.Action {
	case OutboundCreate:
		if err := s.writer.CreateUser(ctx, createUserRequest(local)); err != nil {
			res.Status, res.Message = OutboundFailed, describeOutboundError(err)
			return res
		}
		if s.echo != nil {
			s.echo.Remember(item.WeComUserID)
		}
		if err := s.linkUserID(ctx, item.EmployeeID, item.WeComUserID, writeOnlyFingerprint(local)); err != nil {
			res.Status = OutboundFailed
			res.Message = "企业微信已创建该成员，但回写本地 wecom_userid 失败：" + err.Error()
			return res
		}
		res.Status = OutboundApplied
	case OutboundUpdate:
		if err := s.writer.UpdateUser(ctx, updateUserRequest(local, item.Changes)); err != nil {
			res.Status, res.Message = OutboundFailed, describeOutboundError(err)
			return res
		}
		if s.echo != nil {
			s.echo.Remember(item.WeComUserID)
		}
		// Remember the write-only values that were just written, so the next preview does not propose them again.
		if err := s.markPushed(ctx, item.EmployeeID, writeOnlyFingerprint(local)); err != nil {
			res.Status = OutboundFailed
			res.Message = "企业微信已更新，但记录推送指纹失败：" + err.Error()
			return res
		}
		res.Status = OutboundApplied
	}
	return res
}

// linkUserID writes the userid and the write-only fingerprint back onto the local employee, only while it is still
// unlinked: an employee linked to a different userid in the meantime must not be taken over by this push.
func (s *OutboundService) linkUserID(ctx context.Context, employeeID int, userID, fingerprint string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE employees SET wecom_userid = $2, wecom_pushed_fingerprint = $3, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND (wecom_userid IS NULL OR wecom_userid = '')`,
		employeeID, userID, fingerprint)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("该员工已关联到其他企业微信账号，请人工核对")
	}
	return nil
}

// markPushed records the write-only values that were just written to WeCom.
func (s *OutboundService) markPushed(ctx context.Context, employeeID int, fingerprint string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE employees SET wecom_pushed_fingerprint = $2 WHERE id = $1 AND deleted_at IS NULL`,
		employeeID, fingerprint)
	return err
}

// createUserRequest is the member to create: the department set, the primary department, and every detail the local
// record has. Leaders are not sent on create (WeCom takes is_leader_in_dept on update, with the department set).
func createUserRequest(local OutboundEmployee) *client.CreateUserRequest {
	return &client.CreateUserRequest{
		UserID:         outboundUserID(local),
		Name:           strings.TrimSpace(local.Name),
		Alias:          strings.TrimSpace(local.Alias),
		Mobile:         strings.TrimSpace(local.Phone),
		Department:     mappedDepartmentIDs(local),
		Position:       strings.TrimSpace(local.Position),
		Gender:         genderCode(local.Gender),
		Email:          strings.TrimSpace(local.Email),
		Telephone:      strings.TrimSpace(local.Telephone),
		MainDepartment: mainDepartmentID(local),
	}
}

// updateUserRequest sends only the fields the preview found different. A department change brings is_leader_in_dept
// along, because WeCom aligns both arrays.
func updateUserRequest(local OutboundEmployee, changes []OutboundChange) *client.UpdateUserRequest {
	req := &client.UpdateUserRequest{UserID: outboundUserID(local)}
	sendDepartments := false
	for _, c := range changes {
		switch c.Field {
		case "name":
			req.Name = c.To
		case "position":
			req.Position = c.To
		case "alias":
			req.Alias = c.To
		case "phone":
			req.Mobile = c.To
		case "telephone":
			req.Telephone = c.To
		case "email":
			req.Email = c.To
		case "gender":
			req.Gender = genderCode(c.To)
		case "department", "main_department", "is_leader_in_dept":
			sendDepartments = true
		}
	}
	if sendDepartments {
		req.Department, req.IsLeaderInDept = departmentArrays(local)
		req.MainDepartment = mainDepartmentID(local)
	}
	return req
}

// departmentArrays returns the departments and, aligned with them, 1 for the ones this employee leads.
func departmentArrays(local OutboundEmployee) (depts, leaders []int) {
	mapped := make([]OutboundDepartment, 0, len(local.Departments))
	for _, d := range local.Departments {
		if d.WxDeptID > 0 {
			mapped = append(mapped, d)
		}
	}
	sortDepartments(mapped)
	depts = make([]int, len(mapped))
	leaders = make([]int, len(mapped))
	for i, d := range mapped {
		depts[i] = d.WxDeptID
		if d.Leader {
			leaders[i] = 1
		}
	}
	return depts, leaders
}

func sortDepartments(depts []OutboundDepartment) {
	// The same order mappedDepartmentIDs uses, so the two arrays stay aligned with each other.
	sort.SliceStable(depts, func(i, j int) bool { return depts[i].WxDeptID < depts[j].WxDeptID })
}

func genderCode(gender string) int {
	switch strings.TrimSpace(gender) {
	case "male":
		return 1
	case "female":
		return 2
	}
	return 0
}

// describeOutboundError turns a WeCom refusal into something an operator can act on. The code and text stay in the
// logs, as everywhere else in this module.
func describeOutboundError(err error) string {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		return fmt.Sprintf("写入企业微信失败：%v", err)
	}
	zap.L().Warn("wecom outbound apply: WeCom refused a member write",
		zap.Int("errcode", apiErr.Code), zap.String("errmsg", apiErr.Msg))
	switch apiErr.Code {
	case 60004:
		return "企业微信已存在该 userid，请重新预览后再推送"
	case 60111:
		return "企业微信找不到该成员（可能已被删除），请重新预览"
	case 48002, 48009:
		return "凭证没有写通讯录的权限：确认使用的是通讯录同步 secret（WECOM_CONTACTS_SECRET）"
	case 60011:
		return "该成员或部门不在应用的可见范围内"
	case 60020:
		return "服务器出口 IP 不在企业微信的可信 IP 列表"
	}
	return "企业微信拒绝了这次写入，请查看服务端日志"
}

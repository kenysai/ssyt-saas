package recruit

import (
	"errors"
	"fmt"
	"net/http"
)

// Business errors. The handler turns each into an HTTP status and a stable RECRUIT_* code (response.Fail);
// the frontend looks the code up in recruit.message.* and falls back to the server's message (rims' Chinese
// wording). Where a code can carry details, they are documented next to the error.
var (
	ErrCandidateNotFound      = errors.New("候选人不存在")
	ErrEventNotFound          = errors.New("事件不存在")
	ErrJobNotFound            = errors.New("职位不存在")
	ErrTeamNotFound           = errors.New("项目组不存在")
	ErrTargetJobNotFound      = errors.New("目标岗位不存在")
	ErrProjectNotFound        = errors.New("关联的项目不存在")
	ErrInvalidStatus          = errors.New("无效的候选人状态")
	ErrOnboardNeedsOffer      = errors.New("只有已接受 Offer 的候选人才能改为待入职")
	ErrOnboardedNeedsEmployee = errors.New("只有已关联员工档案的候选人才能改为已入职")
	ErrRejectReasonRequired   = errors.New("将候选人设为「淘汰」时必须填写淘汰原因")
	ErrRejectReasonTooLong    = errors.New("淘汰原因不能超过 64 个字符")
	ErrRejectNoteTooLong      = errors.New("淘汰备注不能超过 500 个字符")
	ErrPhoneRequired          = errors.New("手机号不能为空")
	ErrPhoneInvalid           = errors.New("手机号无法识别")
	ErrNameRequired           = errors.New("姓名不能为空")
	ErrResumeTextRequired     = errors.New("简历内容不能为空")
	ErrPoolCandidateNoJob     = errors.New("储备库中的候选人不能关联职位；请使用「激活」")
	ErrInTrash                = errors.New("回收站中的候选人不能存入储备库，请先还原")
	ErrAlreadyInPool          = errors.New("该候选人已在储备人才库中")
	ErrRecommendNotAllowed    = errors.New("仅「淘汰」状态或储备人才库中的候选人可推荐/激活到其他岗位；如需调岗，请使用「修改职位」")
	ErrSameJob                = errors.New("目标岗位与当前岗位相同，请选择其他岗位")
	ErrAlreadyTrashed         = errors.New("该候选人已在回收站")
	ErrNotInTrash             = errors.New("该候选人不在回收站")
	ErrNeedTrashFirst         = errors.New("请先把候选人移入回收站，再永久删除")
	ErrNoteRequired           = errors.New("备注内容不能为空")
	ErrNoteTooLong            = errors.New("备注内容不能超过 4000 个字符")
	ErrNotANote               = errors.New("系统埋点事件不允许删除")
	ErrNotYourNote            = errors.New("只能删除自己写的备注")
	ErrTeamNameRequired       = errors.New("项目组名称不能为空")
	ErrTeamNameTooLong        = errors.New("项目组名称不能超过 64 个字符")
	ErrTeamNameTaken          = errors.New("项目组名称已存在")
	ErrTeamHasJobs            = errors.New("该项目组下仍有职位，无法删除；请先迁移或删除相关职位")
	ErrJobTitleRequired       = errors.New("职位名称不能为空")
	ErrJobInUse               = errors.New("该职位下仍有流程中的候选人，无法删除；请先处理这些候选人，或将职位状态改为「已结束」")
	ErrEmptyIDs               = errors.New("请选择至少一位候选人")
	ErrInvalidScope           = errors.New("无效的候选人范围")
	ErrInvalidSort            = errors.New("无效的排序方式")

	// The Base城市 of a candidate or a vacancy is a dictionary code (districts) or a hand-typed text, never both; a
	// code that names no live row of the dictionary (000236) is refused rather than stored for a display that would
	// be empty. The same two answers serve both, so a screen words them once.
	ErrRecruitCityConflict    = errors.New("城市与手填城市只能填一个")
	ErrRecruitDistrictUnknown = errors.New("所选城市不存在")
)

// PhoneTakenError is returned when a phone number belongs to another live candidate. Conflict names that
// candidate (the 409 body's error.details is {"conflict": {"id", "name", "phone"}}), but only when the
// requester may see it under their recruitment data scope; otherwise it is nil, the message is generic and
// the answer has no details, so that nobody can probe numbers to learn who else's candidates exist.
type PhoneTakenError struct {
	Conflict  *Conflict
	Restoring bool // the number blocked restoring a candidate from the recycle bin
}

func (e *PhoneTakenError) Error() string {
	prefix := ""
	if e.Restoring {
		prefix = "还原失败："
	}
	if e.Conflict == nil {
		return prefix + "该手机号已被占用"
	}
	return prefix + fmt.Sprintf("手机号 %s 已被候选人 %s (ID=%d) 占用", e.Conflict.Phone, e.Conflict.Name, e.Conflict.ID)
}

// Conflict identifies the candidate that holds a phone number.
type Conflict struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// ValidationError is a 400 on one field. error.details is {"field": "...", "max": n} (max only for
// RECRUIT_FIELD_TOO_LONG), so the frontend can word it in its own language.
type ValidationError struct {
	Code    string
	Field   string
	Message string
	Max     int
}

func (e *ValidationError) Error() string { return e.Message }

const (
	codeFieldInvalid = "RECRUIT_FIELD_INVALID"
	codeFieldTooLong = "RECRUIT_FIELD_TOO_LONG"
	codeSalaryRange  = "RECRUIT_SALARY_RANGE"
)

// invalid is a field whose value is not acceptable.
func invalid(field, message string) error {
	return &ValidationError{Code: codeFieldInvalid, Field: field, Message: message}
}

// tooLong is a text field longer than max characters.
func tooLong(field string, max int, message string) error {
	return &ValidationError{Code: codeFieldTooLong, Field: field, Message: message, Max: max}
}

// errorSpec is how one sentinel error is reported.
type errorSpec struct {
	status int
	code   string
}

var errorSpecs = map[error]errorSpec{
	ErrCandidateNotFound:      {http.StatusNotFound, "RECRUIT_CANDIDATE_NOT_FOUND"},
	ErrEventNotFound:          {http.StatusNotFound, "RECRUIT_EVENT_NOT_FOUND"},
	ErrJobNotFound:            {http.StatusNotFound, "RECRUIT_JOB_NOT_FOUND"},
	ErrTeamNotFound:           {http.StatusNotFound, "RECRUIT_TEAM_NOT_FOUND"},
	ErrTargetJobNotFound:      {http.StatusNotFound, "RECRUIT_TARGET_JOB_NOT_FOUND"},
	ErrProjectNotFound:        {http.StatusBadRequest, "RECRUIT_PROJECT_NOT_FOUND"},
	ErrInvalidStatus:          {http.StatusBadRequest, "RECRUIT_INVALID_STATUS"},
	ErrOnboardNeedsOffer:      {http.StatusConflict, "RECRUIT_ONBOARD_NEEDS_OFFER"},
	ErrOnboardedNeedsEmployee: {http.StatusConflict, "RECRUIT_ONBOARDED_NEEDS_EMPLOYEE"},
	ErrRejectReasonRequired:   {http.StatusBadRequest, "RECRUIT_REJECT_REASON_REQUIRED"},
	ErrRejectReasonTooLong:    {http.StatusBadRequest, "RECRUIT_REJECT_REASON_TOO_LONG"},
	ErrRejectNoteTooLong:      {http.StatusBadRequest, "RECRUIT_REJECT_NOTE_TOO_LONG"},
	ErrPhoneRequired:          {http.StatusBadRequest, "RECRUIT_PHONE_REQUIRED"},
	ErrPhoneInvalid:           {http.StatusBadRequest, "RECRUIT_PHONE_INVALID"},
	ErrNameRequired:           {http.StatusBadRequest, "RECRUIT_NAME_REQUIRED"},
	ErrResumeTextRequired:     {http.StatusBadRequest, "RECRUIT_RESUME_TEXT_REQUIRED"},
	ErrPoolCandidateNoJob:     {http.StatusBadRequest, "RECRUIT_POOL_CANDIDATE_NO_JOB"},
	ErrInTrash:                {http.StatusBadRequest, "RECRUIT_IN_TRASH"},
	ErrAlreadyInPool:          {http.StatusBadRequest, "RECRUIT_ALREADY_IN_POOL"},
	ErrRecommendNotAllowed:    {http.StatusBadRequest, "RECRUIT_RECOMMEND_NOT_ALLOWED"},
	ErrSameJob:                {http.StatusBadRequest, "RECRUIT_SAME_JOB"},
	ErrAlreadyTrashed:         {http.StatusBadRequest, "RECRUIT_ALREADY_TRASHED"},
	ErrNotInTrash:             {http.StatusBadRequest, "RECRUIT_NOT_IN_TRASH"},
	ErrNeedTrashFirst:         {http.StatusBadRequest, "RECRUIT_NEED_TRASH_FIRST"},
	ErrNoteRequired:           {http.StatusBadRequest, "RECRUIT_NOTE_REQUIRED"},
	ErrNoteTooLong:            {http.StatusBadRequest, "RECRUIT_NOTE_TOO_LONG"},
	ErrNotANote:               {http.StatusForbidden, "RECRUIT_NOT_A_NOTE"},
	ErrNotYourNote:            {http.StatusForbidden, "RECRUIT_NOT_YOUR_NOTE"},
	ErrTeamNameRequired:       {http.StatusBadRequest, "RECRUIT_TEAM_NAME_REQUIRED"},
	ErrTeamNameTooLong:        {http.StatusBadRequest, "RECRUIT_TEAM_NAME_TOO_LONG"},
	ErrTeamNameTaken:          {http.StatusConflict, "RECRUIT_TEAM_NAME_TAKEN"},
	ErrTeamHasJobs:            {http.StatusConflict, "RECRUIT_TEAM_HAS_JOBS"},
	ErrJobTitleRequired:       {http.StatusBadRequest, "RECRUIT_JOB_TITLE_REQUIRED"},
	ErrJobInUse:               {http.StatusConflict, "RECRUIT_JOB_IN_USE"},
	ErrEmptyIDs:               {http.StatusBadRequest, "RECRUIT_EMPTY_IDS"},
	ErrInvalidScope:           {http.StatusBadRequest, "RECRUIT_INVALID_SCOPE"},
	ErrInvalidSort:            {http.StatusBadRequest, "RECRUIT_INVALID_SORT"},
	ErrRecruitCityConflict:    {http.StatusBadRequest, "RECRUIT_CITY_CONFLICT"},
	ErrRecruitDistrictUnknown: {http.StatusBadRequest, "RECRUIT_DISTRICT_UNKNOWN"},
}

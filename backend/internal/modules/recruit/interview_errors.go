package recruit

import (
	"errors"
	"net/http"
)

// The business errors of the interview endpoints. They are registered into errorSpecs from here (init), so that
// errors.go, which the other recruitment milestones touch as well, stays as it is. The frontend words each code
// in recruit.message.* (the Chinese below is what rims said, and the fallback when a code has no wording).
var (
	ErrInterviewNotFound   = errors.New("面试记录不存在")
	ErrPoolNoInterview     = errors.New("该候选人在储备人才库中，请先从储备库激活到岗位")
	ErrInterviewLocked     = errors.New("已录入结果（通过 / 未通过）的面试不可删除；如需更正，请直接编辑该条记录。")
	ErrInterviewerRequired = errors.New("请填写面试官姓名")
	ErrAppointmentRequired = errors.New("请填写面试时间")
	ErrMeetingTextRequired = errors.New("请粘贴会议邀请文本或链接")
	ErrFeedbackLinkInvalid = errors.New("反馈链接无效")
	ErrFeedbackLinkExpired = errors.New("反馈链接已过期，请联系 HR 重新生成")
	ErrFeedbackAlreadyDone = errors.New("您已提交过反馈，无法重复提交")
	ErrFeedbackTooShort    = errors.New("请填写详细评语（至少 10 字）")
)

func init() {
	for err, spec := range map[error]errorSpec{
		ErrInterviewNotFound:   {http.StatusNotFound, "RECRUIT_INTERVIEW_NOT_FOUND"},
		ErrPoolNoInterview:     {http.StatusBadRequest, "RECRUIT_POOL_NO_INTERVIEW"},
		ErrInterviewLocked:     {http.StatusBadRequest, "RECRUIT_INTERVIEW_LOCKED"},
		ErrInterviewerRequired: {http.StatusBadRequest, "RECRUIT_INTERVIEWER_REQUIRED"},
		ErrAppointmentRequired: {http.StatusBadRequest, "RECRUIT_APPOINTMENT_REQUIRED"},
		ErrMeetingTextRequired: {http.StatusBadRequest, "RECRUIT_MEETING_TEXT_REQUIRED"},
		ErrFeedbackLinkInvalid: {http.StatusNotFound, "RECRUIT_FEEDBACK_LINK_INVALID"},
		ErrFeedbackLinkExpired: {http.StatusGone, "RECRUIT_FEEDBACK_LINK_EXPIRED"},
		ErrFeedbackAlreadyDone: {http.StatusConflict, "RECRUIT_FEEDBACK_ALREADY_SUBMITTED"},
		ErrFeedbackTooShort:    {http.StatusBadRequest, "RECRUIT_FEEDBACK_TOO_SHORT"},
	} {
		errorSpecs[err] = spec
	}
}

package recruit

import (
	"errors"
	"net/http"
)

// Business errors of the written exam and of its public answer link. Like the offers' they are merged into
// errorSpecs in init(), so the milestones that add errors do not edit the same table; the codes are words the
// frontend translates (recruit.message.*), the Chinese is the fallback (rims' wording where rims had a message).
var (
	ErrExamNotFound             = errors.New("笔试记录不存在")
	ErrExamNoResume             = errors.New("候选人无简历正文，无法出题")
	ErrExamTooMany              = errors.New("该候选人的笔试已达上限，请先作废不用的笔试")
	ErrExamSendSubmitted        = errors.New("候选人已交卷，无法再发送")
	ErrExamInProgress           = errors.New("候选人正在作答，重新生成链接会让他当前的页面失效")
	ErrExamNotSubmitted         = errors.New("候选人尚未交卷，无法判卷")
	ErrExamGrading              = errors.New("这套笔试正在判卷，请稍后")
	ErrExamReviewState          = errors.New("候选人交卷后才能复核")
	ErrExamLinkInvalid          = errors.New("笔试链接无效")
	ErrExamLinkExpired          = errors.New("笔试链接已过期，请联系 HR 重新生成")
	ErrExamAlreadySubmitted     = errors.New("您已交卷，无法重复提交")
	ErrExamNotStarted           = errors.New("请先开始作答")
	ErrExamTimeUp               = errors.New("作答时间已到，系统已按最后保存的答案交卷")
	ErrExamBodyTooLarge         = errors.New("答案内容过长")
	ErrInterviewQuestionChanged = errors.New("面试题列表已变化，请刷新后再操作")
)

var examErrorSpecs = map[error]errorSpec{
	ErrExamNotFound:      {http.StatusNotFound, "RECRUIT_EXAM_NOT_FOUND"},
	ErrExamNoResume:      {http.StatusBadRequest, "RECRUIT_EXAM_NO_RESUME"},
	ErrExamTooMany:       {http.StatusConflict, "RECRUIT_EXAM_TOO_MANY"},
	ErrExamSendSubmitted: {http.StatusConflict, "RECRUIT_EXAM_SEND_SUBMITTED"},
	ErrExamInProgress:    {http.StatusConflict, "RECRUIT_EXAM_IN_PROGRESS"},
	ErrExamNotSubmitted:  {http.StatusBadRequest, "RECRUIT_EXAM_NOT_SUBMITTED"},
	ErrExamGrading:       {http.StatusConflict, "RECRUIT_EXAM_GRADING"},
	ErrExamReviewState:   {http.StatusConflict, "RECRUIT_EXAM_REVIEW_STATE"},
	// The public link never answers 401 or 403 (the frontend's client would refresh the token and leave for the sign-in
	// page), and never says anything about an exam that is not the link's own.
	ErrExamLinkInvalid:          {http.StatusNotFound, "RECRUIT_EXAM_LINK_INVALID"},
	ErrExamLinkExpired:          {http.StatusGone, "RECRUIT_EXAM_LINK_EXPIRED"},
	ErrExamAlreadySubmitted:     {http.StatusConflict, "RECRUIT_EXAM_ALREADY_SUBMITTED"},
	ErrExamNotStarted:           {http.StatusConflict, "RECRUIT_EXAM_NOT_STARTED"},
	ErrExamTimeUp:               {http.StatusConflict, "RECRUIT_EXAM_TIME_UP"},
	ErrExamBodyTooLarge:         {http.StatusRequestEntityTooLarge, "RECRUIT_EXAM_BODY_TOO_LARGE"},
	ErrInterviewQuestionChanged: {http.StatusConflict, "RECRUIT_INTERVIEW_QUESTION_CHANGED"},
}

// The code of an exam that is gone while a stream was working on it.
const (
	sseCodeExamNotFound = "RECRUIT_EXAM_NOT_FOUND"
	sseCodeExamTooMany  = "RECRUIT_EXAM_TOO_MANY"
)

func init() {
	for err, spec := range examErrorSpecs {
		if _, dup := errorSpecs[err]; dup {
			panic("recruit: error registered twice: " + err.Error())
		}
		errorSpecs[err] = spec
	}
	sseMessages[sseCodeExamNotFound] = ErrExamNotFound.Error()
	sseMessages[sseCodeExamTooMany] = ErrExamTooMany.Error()
}

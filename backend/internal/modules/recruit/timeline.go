package recruit

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// EventType is a kind of candidate timeline event. The set is the CHECK constraint of
// candidate_timeline_events.event_type (later milestones' events are already allowed there).
type EventType string

const (
	EventCreated             EventType = "候选人入库"
	EventNote                EventType = "沟通备注"
	EventStatusChange        EventType = "状态变更"
	EventInterviewScheduled  EventType = "面试已安排"
	EventInterviewResult     EventType = "面试结果录入"
	EventRecommended         EventType = "重新推荐到其他岗位"
	EventStabilityUpdate     EventType = "稳定性评估更新"
	EventJobChanged          EventType = "目标职位变更"
	EventSoftDeleted         EventType = "移入回收站"
	EventRestored            EventType = "从回收站还原"
	EventInfoUpdated         EventType = "基础信息修改"
	EventOfferSent           EventType = "Offer已发出"
	EventOfferAccepted       EventType = "Offer已接受"
	EventOfferRejected       EventType = "Offer已拒绝"
	EventOfferWithdrawn      EventType = "Offer已撤回"
	EventOfferVoided         EventType = "Offer已作废"
	EventInterviewerFeedback EventType = "面试官反馈已提交"
	EventExamSent            EventType = "笔试链接已发送"
	EventExamSubmitted       EventType = "笔试已交卷"
	EventExamGraded          EventType = "笔试已判卷"
	EventPooled              EventType = "加入储备人才库"
	EventPoolActivated       EventType = "从储备库激活到岗位"
	EventEmployeeLinked      EventType = "员工档案变更"
)

// TimelineEvent is a row to write. Operator nil = the system or a public link.
type TimelineEvent struct {
	CandidateID int
	Type        EventType
	Content     string
	From, To    string
	Operator    *string
}

const (
	maxNoteLen       = 4000
	maxInfoChanges   = 6
	stabilityPreview = 120
	maxTimelineValue = 64
	noJobText        = "（未关联岗位）"
	noJobChangeText  = "未关联职位"
	infoEmptyText    = "空"
	stabilityCleared = "(已清空)"
)

// truncateRunes cuts s to at most n characters.
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// timelineValue fits text into from_value / to_value (VARCHAR(64)); the full text is kept in content.
func timelineValue(s string) string { return truncateRunes(s, maxTimelineValue) }

// fieldChange is one edited basic field: its label and the old and new values as text.
type fieldChange struct{ Label, Old, New string }

// infoUpdatedContent is the content of a 基础信息修改 event: at most six "label: old → new" parts joined by
// "；", with "..." appended when there were more. An empty value shows as 空.
func infoUpdatedContent(changes []fieldChange) string {
	orEmpty := func(s string) string {
		if s == "" {
			return infoEmptyText
		}
		return s
	}
	parts := make([]string, 0, maxInfoChanges)
	for i, c := range changes {
		if i >= maxInfoChanges {
			break
		}
		parts = append(parts, fmt.Sprintf("%s: %s → %s", c.Label, orEmpty(c.Old), orEmpty(c.New)))
	}
	out := strings.Join(parts, "；")
	if len(changes) > maxInfoChanges {
		out += "..."
	}
	return out
}

// stabilityUpdatedContent is the content of a 稳定性评估更新 event: the first 120 characters of the new text,
// "..." when it is longer, "(已清空)" when cleared.
func stabilityUpdatedContent(text string) string {
	if text == "" {
		return stabilityCleared
	}
	if utf8.RuneCountInString(text) > stabilityPreview {
		return truncateRunes(text, stabilityPreview) + "..."
	}
	return text
}

// jobChangedContent is the content of a 目标职位变更 event.
func jobChangedContent(oldTitle, newTitle string) string {
	if oldTitle == "" {
		oldTitle = noJobChangeText
	}
	if newTitle == "" {
		newTitle = noJobChangeText
	}
	return oldTitle + " → " + newTitle
}

// rejectionContent is the content of a 状态变更 event into 淘汰.
func rejectionContent(r Rejection) string {
	s := "淘汰原因：" + r.Reason
	if r.Note != "" {
		s += "；备注：" + r.Note
	}
	return s
}

// createdContent, softDeletedContent and restoredContent name who did it.
func createdContent(user string) string     { return "由 " + user + " 录入" }
func softDeletedContent(user string) string { return "由 " + user + " 移入回收站" }
func restoredContent(user string, batch bool) string {
	if batch {
		return "由 " + user + " 从回收站批量还原"
	}
	return "由 " + user + " 从回收站还原"
}

// pooledContent is the content of a 加入储备人才库 event: the vacancy it came from and why.
func pooledContent(oldJobTitle string, reason, note *string) string {
	if oldJobTitle == "" {
		oldJobTitle = noJobText
	}
	why := "未填写"
	if reason != nil {
		why = *reason
	}
	s := "原岗位：" + oldJobTitle + "；原因：" + why
	if note != nil {
		s += "；备注：" + *note
	}
	return s
}

// jobLabel is "team · title", the way a vacancy is named in recommendation events.
func jobLabel(team, title string) string { return team + " · " + title }

// recommendContent is the content of a recommendation or activation event.
func recommendContent(oldLabel, newLabel, note string) string {
	s := oldLabel + "  →  " + newLabel
	if note != "" {
		s += "。备注：" + note
	}
	return s
}

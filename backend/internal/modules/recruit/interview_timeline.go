package recruit

import (
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// The wording of the interview timeline events and of the text a public feedback submission stores. All times
// are Beijing time (bizdate.Zone), whatever zone the server runs in.

// interviewScheduledContent is the content of a 面试已安排 event.
func interviewScheduledContent(round int, at time.Time, interviewer string) string {
	return fmt.Sprintf("第 %d 轮面试已安排 · %s · 面试官 %s", round, at.In(bizdate.Zone).Format("2006-01-02 15:04"), interviewer)
}

// interviewResultContent is the content of a 面试结果录入 event.
func interviewResultContent(round int, interviewer string, res InterviewResult) string {
	return fmt.Sprintf("第 %d 轮 · %s · %s", round, interviewer, res)
}

// feedbackSubmittedContent is the content of a 面试官反馈已提交 event; the recommendation is optional.
func feedbackSubmittedContent(round int, interviewer, recommendation string) string {
	s := fmt.Sprintf("第 %d 轮 · %s · 已通过反馈链接提交评价", round, interviewer)
	if recommendation != "" {
		s += "（建议：" + recommendation + "）"
	}
	return s
}

// stars is n filled stars out of five.
func stars(n int) string { return strings.Repeat("★", n) + strings.Repeat("☆", 5-n) }

// FeedbackInput is what an interviewer submits through the public link. A rating of nil was not given.
type FeedbackInput struct {
	TechnicalRating, CommunicationRating, LearningRating *int
	OverallRecommendation                                string
	TechnicalFeedback                                    string
}

// feedbackText is the text stored in interviews.technical_feedback: the ratings that were given, the overall
// recommendation if one was chosen, and the comment.
func feedbackText(in FeedbackInput) string {
	var lines []string
	var ratings []string
	for _, r := range []struct {
		label string
		v     *int
	}{{"技术", in.TechnicalRating}, {"沟通", in.CommunicationRating}, {"学习", in.LearningRating}} {
		if r.v != nil {
			ratings = append(ratings, r.label+" "+stars(*r.v))
		}
	}
	if len(ratings) > 0 {
		lines = append(lines, "【评分】"+strings.Join(ratings, " | "))
	}
	if in.OverallRecommendation != "" {
		lines = append(lines, "【总体建议】"+in.OverallRecommendation)
	}
	lines = append(lines, "【详细评语】", strings.TrimSpace(in.TechnicalFeedback))
	return strings.Join(lines, "\n")
}

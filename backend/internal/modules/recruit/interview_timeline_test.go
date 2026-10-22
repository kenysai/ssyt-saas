package recruit

import (
	"testing"
	"time"
)

func TestInterviewEventContents(t *testing.T) {
	// 02:00 UTC is 10:00 in Beijing, whatever zone the server runs in
	at := time.Date(2026, 5, 25, 2, 0, 0, 0, time.UTC)
	if got := interviewScheduledContent(2, at, "王成龙"); got != "第 2 轮面试已安排 · 2026-05-25 10:00 · 面试官 王成龙" {
		t.Errorf("scheduled: %q", got)
	}
	// the date can differ too: 20:30 UTC is already the next day in Beijing
	late := time.Date(2026, 5, 25, 20, 30, 0, 0, time.UTC)
	if got := interviewScheduledContent(1, late, "A"); got != "第 1 轮面试已安排 · 2026-05-26 04:30 · 面试官 A" {
		t.Errorf("scheduled across midnight: %q", got)
	}
	if got := interviewResultContent(1, "林冠中", ResultPass); got != "第 1 轮 · 林冠中 · 通过" {
		t.Errorf("result: %q", got)
	}
	if got := feedbackSubmittedContent(3, "李四", ""); got != "第 3 轮 · 李四 · 已通过反馈链接提交评价" {
		t.Errorf("feedback without a recommendation: %q", got)
	}
	if got := feedbackSubmittedContent(3, "李四", "待定"); got != "第 3 轮 · 李四 · 已通过反馈链接提交评价（建议：待定）" {
		t.Errorf("feedback with a recommendation: %q", got)
	}
}

func TestStars(t *testing.T) {
	for n, want := range map[int]string{1: "★☆☆☆☆", 3: "★★★☆☆", 5: "★★★★★"} {
		if got := stars(n); got != want {
			t.Errorf("stars(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestFeedbackText(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		name string
		in   FeedbackInput
		want string
	}{
		{"everything", FeedbackInput{TechnicalRating: n(4), CommunicationRating: n(3), LearningRating: n(5), OverallRecommendation: "通过", TechnicalFeedback: "  基础扎实，表达清楚。 \n"},
			"【评分】技术 ★★★★☆ | 沟通 ★★★☆☆ | 学习 ★★★★★\n【总体建议】通过\n【详细评语】\n基础扎实，表达清楚。"},
		{"only the ratings that were given", FeedbackInput{CommunicationRating: n(2), TechnicalFeedback: "沟通一般，需要多练习"},
			"【评分】沟通 ★★☆☆☆\n【详细评语】\n沟通一般，需要多练习"},
		{"no ratings", FeedbackInput{OverallRecommendation: "未通过", TechnicalFeedback: "技术深度不够，项目经验偏浅"},
			"【总体建议】未通过\n【详细评语】\n技术深度不够，项目经验偏浅"},
		{"the comment only", FeedbackInput{TechnicalFeedback: "整体表现不错，建议进入下一轮"},
			"【详细评语】\n整体表现不错，建议进入下一轮"},
	}
	for _, c := range cases {
		if got := feedbackText(c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

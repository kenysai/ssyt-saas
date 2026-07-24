package recruitment

import (
	"strings"
	"testing"
)

func TestFormatInterviewFeedback(t *testing.T) {
	tech := 4
	comm := 5
	req := &InterviewFeedbackSubmitRequest{
		TechnicalRating:       &tech,
		CommunicationRating:   &comm,
		OverallRecommendation: "通过",
		TechnicalFeedback:     "扎实的基础功底，推荐进入下一轮。",
	}

	got := formatInterviewFeedback(req)

	if !strings.Contains(got, "技术 ★★★★☆") {
		t.Errorf("formatInterviewFeedback() = %q, want it to contain %q", got, "技术 ★★★★☆")
	}
	if !strings.Contains(got, "沟通 ★★★★★") {
		t.Errorf("formatInterviewFeedback() = %q, want it to contain %q", got, "沟通 ★★★★★")
	}
	if !strings.Contains(got, "【总体建议】通过") {
		t.Errorf("formatInterviewFeedback() = %q, want it to contain %q", got, "【总体建议】通过")
	}
	if !strings.Contains(got, "扎实的基础功底，推荐进入下一轮。") {
		t.Errorf("formatInterviewFeedback() = %q, want it to contain the free-text feedback", got)
	}
}

func TestFormatInterviewFeedbackNoRatings(t *testing.T) {
	req := &InterviewFeedbackSubmitRequest{
		TechnicalFeedback: "候选人表现一般",
	}

	got := formatInterviewFeedback(req)

	if strings.Contains(got, "【评分】") {
		t.Errorf("formatInterviewFeedback() = %q, want no 【评分】 section when no ratings given", got)
	}
	if !strings.Contains(got, "候选人表现一般") {
		t.Errorf("formatInterviewFeedback() = %q, want it to contain the free-text feedback", got)
	}
}

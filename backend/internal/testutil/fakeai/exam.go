package fakeai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The written exam's two steps: the exam writer ("笔试出题官") and the exam grader ("笔试判卷官").
const (
	KindExamGenerate Kind = "exam_generate"
	KindExamGrade    Kind = "exam_grade"
)

var (
	examCountRe = regexp.MustCompile(`- (单选题|多选题|简答题|代码题) (\d+) 道`)
	examGradeRe = regexp.MustCompile(`(?s)# 笔试题目[^\n]*\n(.*?)\n\n# 候选人作答[^\n]*\n(.*?)\n\n请逐题判分`)
)

// ExamGenerateContent is a paper made by a cooperative model: the counts the prompt asks for (6 questions when it asks
// for none), choice questions with 4 options and an answer, short answers and code questions with scoring points as a
// list, every score 10 (the code normalises them to 100 in total).
func ExamGenerateContent(req Request) string {
	counts := map[string]int{}
	for _, m := range examCountRe.FindAllStringSubmatch(req.User, -1) {
		counts[m[1]], _ = strconv.Atoi(m[2])
	}
	if len(counts) == 0 {
		counts = map[string]int{"单选题": 2, "多选题": 1, "简答题": 2, "代码题": 1}
	}
	var qs []any
	add := func(q map[string]any) {
		q["id"] = len(qs) + 1
		q["score"] = 10
		qs = append(qs, q)
	}
	opts := []any{"A. 选项一", "B. 选项二", "C. 选项三", "D. 选项四"}
	for i := 0; i < counts["单选题"]; i++ {
		add(map[string]any{"type": "single_choice", "dimension": "基础知识", "question": fmt.Sprintf("单选题 %d：以下哪项正确？", i+1), "options": opts, "answer": "A"})
	}
	for i := 0; i < counts["多选题"]; i++ {
		add(map[string]any{"type": "multiple_choice", "dimension": "岗位核心技能", "question": fmt.Sprintf("多选题 %d：以下哪些正确？", i+1), "options": opts, "answer": []any{"A", "C"}})
	}
	for i := 0; i < counts["简答题"]; i++ {
		dim := "简历真实性核验"
		if i%2 == 1 {
			dim = "解决问题能力"
		}
		add(map[string]any{"type": "short_answer", "dimension": dim, "question": fmt.Sprintf("简答题 %d：请说明你在项目中的做法。", i+1),
			"scoring_points": []any{"说明整体思路", "给出关键步骤", "提到风险与取舍"}})
	}
	for i := 0; i < counts["代码题"]; i++ {
		add(map[string]any{"type": "code", "dimension": "岗位核心技能", "question": fmt.Sprintf("代码题 %d：阅读下面的代码，指出 bug。\n```python\ndef f(x):\n    return x+1\n```", i+1),
			"language": "python", "scoring_points": []any{"指出问题所在", "给出修复方案"}})
	}
	return mustJSON(map[string]any{"duration_minutes": 60, "total_score": 100, "questions": qs})
}

// ExamGradeContent is a grading by a cooperative model: every question it was sent gets its full score when the answer
// has any text and 0 when it has none; the model's own total is the sum, its recommendation 推荐进面.
func ExamGradeContent(req Request) string {
	m := examGradeRe.FindStringSubmatch(req.User)
	var questions []struct {
		ID    int    `json:"id"`
		Score int    `json:"score"`
		Type  string `json:"type"`
	}
	answers := map[string]any{}
	if m != nil {
		_ = json.Unmarshal([]byte(m[1]), &questions)
		_ = json.Unmarshal([]byte(m[2]), &answers)
	}
	var per []any
	total := 0
	for _, q := range questions {
		got := 0
		if s, _ := answers[strconv.Itoa(q.ID)].(string); strings.TrimSpace(s) != "" {
			got = q.Score
		}
		total += got
		comment := "回答完整"
		if got == 0 {
			comment = "未作答"
		}
		per = append(per, map[string]any{"id": q.ID, "got": got, "full": q.Score, "comment": comment})
	}
	return mustJSON(map[string]any{
		"total_score": total, "dimension_scores": map[string]any{}, "per_question": per, "overall_comment": "整体表现良好",
		"strengths": []any{"思路清晰"}, "weaknesses": []any{"细节不足"}, "recommendation": "推荐进面",
		"interview_followups": []any{"请详细讲讲你在项目中遇到的最大困难", "你如何评估方案的风险"},
	})
}

// examEmptySkeleton is the valid-but-empty reply of the exam steps.
func examEmptySkeleton(k Kind) string {
	if k == KindExamGenerate {
		return mustJSON(map[string]any{"duration_minutes": 0, "total_score": 100, "questions": []any{}})
	}
	return mustJSON(map[string]any{"total_score": 0, "dimension_scores": map[string]any{}, "per_question": []any{}, "overall_comment": "",
		"strengths": []any{}, "weaknesses": []any{}, "recommendation": "谨慎", "interview_followups": []any{}})
}

// examKindOf recognises the exam steps by the words of their system prompts.
func examKindOf(system string) (Kind, bool) {
	switch {
	case strings.Contains(system, "笔试出题官"):
		return KindExamGenerate, true
	case strings.Contains(system, "笔试判卷官"):
		return KindExamGrade, true
	}
	return "", false
}

package recruit

import "fmt"

// The words of the timeline events of an exam (rims' wording). The submission event has no operator: it is the
// candidate (or the clock) that did it.

// examSentContent is the content of a 笔试链接已发送 event.
func examSentContent(difficulty string, questions int) string {
	return fmt.Sprintf("笔试链接已生成（%s，%d 题）", difficulty, questions)
}

// examSubmittedContent is the content of a 笔试已交卷 event: the submission kind says how it came about.
func examSubmittedContent(kind string) string {
	s := "候选人已通过笔试链接交卷"
	switch kind {
	case submitClientTimeout:
		s += "（超时自动交卷）"
	case submitServerTimeout:
		s += "（系统按最后保存的答案交卷）"
	}
	return s
}

// examGradedContent is the content of a 笔试已判卷 event.
func examGradedContent(total int, recommendation string) string {
	return fmt.Sprintf("笔试判卷完成：%d 分 · %s", total, recommendation)
}

// The submission kinds (written_exams.submit_kind).
const (
	submitCandidate     = "candidate"
	submitClientTimeout = "client_timeout"
	submitServerTimeout = "server_timeout"
)

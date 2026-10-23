package recruit

import (
	"regexp"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

// What goes to the model that writes the exam: the exam does not need the candidate's way of being reached, so the
// resume is sent without it. The masking itself is the TypeSafe client's helper (mobile numbers with their
// separators, e-mail addresses, 18-digit ID numbers, links cut to their host, the candidate's name); the WeChat id
// is added here, with other chat ids (VX, WeChat, QQ) and landline numbers with an area code. What stays: a chat id
// written without a label and a colon, street addresses, and landlines without an area code.

const (
	examMaskWeChat = "[微信]"
	examMaskPhone  = "[电话]"
)

var (
	// a chat id after its label and a colon: 微信：x, 微信号: x, WeChat: x, VX: x, v信：x, QQ：x, QQ号：x
	weChatRe = regexp.MustCompile(`(?i)((?:微信(?:号|\s*id)?|\bwe\s?chat(?:\s*id)?|\bweixin|\bwx|\bvx|v信|\bqq(?:号)?)\s*[：:]\s*)[^\s,，;；、]+`)
	// 微信号 abc123 / 微信 id abc123 without a colon
	weChatNoColonRe = regexp.MustCompile(`(?i)(微信(?:号|\s*id)\s+)[a-z][\w-]{5,19}`)
	// 010-12345678, 0755 1234567, (021)12345678
	landlineRe = regexp.MustCompile(`(?:\b0\d{2,3}[- ]\d{7,8}\b|\(0\d{2,3}\)\s?\d{7,8}\b)`)
)

// examRedactContacts removes the contact details from a resume text and replaces the candidate's name.
func examRedactContacts(text, candidateName string) string {
	text = weChatRe.ReplaceAllString(text, "${1}"+examMaskWeChat)
	text = weChatNoColonRe.ReplaceAllString(text, "${1}"+examMaskWeChat)
	text = landlineRe.ReplaceAllString(text, examMaskPhone)
	return typesafe.Mask(text, candidateName)
}

package recruit

import (
	"regexp"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

// What goes to the model that writes the exam: the exam does not need the candidate's way of being reached, so the
// resume is sent without it. The masking itself is the TypeSafe client's helper (mobile numbers with their
// separators, e-mail addresses, 18-digit ID numbers, links cut to their host, the candidate's name); the WeChat id
// is added here.

const examMaskWeChat = "[微信]"

var weChatRe = regexp.MustCompile(`(微信(?:号)?)\s*[：:]\s*\S+`)

// examRedactContacts removes the contact details from a resume text and replaces the candidate's name.
func examRedactContacts(text, candidateName string) string {
	text = weChatRe.ReplaceAllString(text, "${1}："+examMaskWeChat)
	return typesafe.Mask(text, candidateName)
}

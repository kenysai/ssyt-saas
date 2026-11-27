package recruit

import "strings"

// The words of the timeline events that offers write (rims' wording).
const (
	offerAcceptedByHRContent   = "候选人接受 Offer，等待入职"
	offerAcceptedByLinkContent = "候选人通过自助链接接受 Offer 并完成电子签名，等待入职"
	offerRejectedMovedContent  = "Offer 被拒绝，候选人移入淘汰"
	offerWithdrawnContent      = "Offer 已撤回"
	offerVoidedContent         = "候选人被淘汰，已接受的 Offer 作废"
	offerRejectedByHRPrefix    = "候选人拒绝 Offer"
	offerDeclinedByLinkPrefix  = "候选人通过自助链接婉拒 Offer"
)

func trimmed(s string) string { return strings.TrimSpace(s) }

// offerSentContent is the content of an Offer已发出 event: the position and the salary text, "—" when empty.
func offerSentContent(position, salaryText string) string {
	dash := func(s string) string {
		if s == "" {
			return "—"
		}
		return s
	}
	return "Offer 已发出｜岗位：" + dash(position) + "，月薪：" + dash(salaryText)
}

// offerRejectedContent is "<prefix>[，原因：<reason>]".
func offerRejectedContent(prefix, reason string) string {
	if reason == "" {
		return prefix
	}
	return prefix + "，原因：" + reason
}

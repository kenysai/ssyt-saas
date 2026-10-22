package recruit

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// Reading a pasted meeting invitation: the link, the platform and the time of the meeting. rims' version also
// fetched the link from the server; this one never does (no I/O at all), so a pasted URL can make the server
// call nothing and nobody can aim it at an internal address.

const (
	maxMeetingLinkLen = 512
	noTimeFoundText   = "未在文本中识别到面试时间，请粘贴完整的会议邀请文本（含时间），或手动填写面试时间。"
	// the years a recognised date may have: a Postgres timestamp and an RFC 3339 value both hold more, but
	// nothing outside this range is an interview.
	minInterviewYear = 1900
	maxInterviewYear = 2200
)

// ParseResult is what ParseInvitation found. AppointmentTime is RFC 3339 in Beijing time (+08:00), nil when no
// time was found; the other fields are empty when not found.
type ParseResult struct {
	MeetingLink     string  `json:"meeting_link"`
	MeetingPlatform string  `json:"meeting_platform"`
	AppointmentTime *string `json:"appointment_time"`
	RawTimeHint     string  `json:"raw_time_hint"`
	ScrapeError     string  `json:"scrape_error"`
}

var (
	// a link ends at white space, a quote, a bracket or any non-ASCII character: rims' pattern ran on into the
	// Chinese text that follows a link written without a space, and the link it stored did not work (only the
	// scheme is case-insensitive: under (?i) the excluded range would swallow letters such as s and k by case folding)
	urlPattern = regexp.MustCompile(`(?i:https?)://[^\s<>"'\x{80}-\x{10FFFF}]+`)
	// between the date and the time there may be spaces, a weekday and the like (at most 15 characters, no digit)
	timeSep = `(?:[^\d\n]{0,15}?)`
	// the three formats of rims, tried in this order; each is the groups it captures and the expression
	timePatterns = []struct {
		withYear bool
		re       *regexp.Regexp
	}{
		{true, regexp.MustCompile(`(\d{4})[-/年.](\d{1,2})[-/月.](\d{1,2})[日号]?` + timeSep + `(\d{1,2})[:：](\d{2})`)},
		{false, regexp.MustCompile(`(\d{1,2})月(\d{1,2})[日号]?` + timeSep + `(\d{1,2})[:：](\d{2})`)},
		{false, regexp.MustCompile(`(\d{1,2})/(\d{1,2})` + timeSep + `(\d{1,2})[:：](\d{2})`)},
	}
)

// platformDomains is in rims' order: the first domain the link's host is, or is a subdomain of, names the platform.
var platformDomains = []struct{ domain, name string }{
	{"meeting.tencent.com", "腾讯会议"},
	{"wemeet.qq.com", "腾讯会议"},
	{"meeting.dingtalk.com", "钉钉"},
	{"dingtalk.com", "钉钉"},
	{"vc.feishu.cn", "飞书"},
	{"feishu.cn", "飞书"},
	{"larksuite.com", "飞书"},
	{"meet.google.com", "Google Meet"},
	{"zoom.us", "Zoom"},
	{"meeting.qq.com", "企业微信"},
}

// firstURL is the first http(s) link of text, without the punctuation that ends a sentence; "" when there is
// none or it is longer than a meeting_link may be.
func firstURL(text string) string {
	u := strings.TrimRight(urlPattern.FindString(text), "。，,.;；)」』】")
	if len(u) > maxMeetingLinkLen {
		return ""
	}
	return u
}

// detectPlatform names the meeting platform of a link by its host: exactly a platform's domain or a subdomain
// of it. A platform name in the path or the query (evil.example/?x=zoom.us) or in front of another domain
// (meeting.tencent.com.evil.example) is not the platform.
func detectPlatform(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range platformDomains {
		if host == p.domain || strings.HasSuffix(host, "."+p.domain) {
			return p.name
		}
	}
	return ""
}

// meetingTime finds the first time in text that is a real date and time (Beijing time); the year of the formats
// without one is the current year in Beijing. hint is the text that matched.
func meetingTime(text string, now time.Time) (at time.Time, hint string, ok bool) {
	for _, p := range timePatterns {
		m := p.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		nums := make([]int, 0, 5)
		for _, g := range m[1:] {
			n, _ := strconv.Atoi(g)
			nums = append(nums, n)
		}
		year := now.In(bizdate.Zone).Year()
		if p.withYear {
			year, nums = nums[0], nums[1:]
		}
		mo, d, hh, mm := nums[0], nums[1], nums[2], nums[3]
		if year < minInterviewYear || year > maxInterviewYear {
			continue
		}
		t := time.Date(year, time.Month(mo), d, hh, mm, 0, 0, bizdate.Zone)
		// a date that does not exist (February 31st) is normalised by time.Date into another day: skip it
		if t.Year() != year || int(t.Month()) != mo || t.Day() != d || t.Hour() != hh || t.Minute() != mm {
			continue
		}
		return t, m[0], true
	}
	return time.Time{}, "", false
}

// ParseInvitation reads a pasted invitation (or just a link). It returns the first link and its platform, and
// the first meeting time in the text. A link without a time in the text answers with an explanation.
func ParseInvitation(text string, now time.Time) ParseResult {
	text = strings.TrimSpace(text)
	res := ParseResult{}
	if link := firstURL(text); link != "" {
		res.MeetingLink = link
		res.MeetingPlatform = detectPlatform(link)
	}
	if at, hint, ok := meetingTime(text, now); ok {
		s := at.Format(time.RFC3339)
		res.AppointmentTime = &s
		res.RawTimeHint = hint
	} else if res.MeetingLink != "" {
		res.ScrapeError = noTimeFoundText
	}
	return res
}

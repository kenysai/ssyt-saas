package recruit

import (
	"strings"
	"testing"
	"time"
)

// the clock of the tests: 2026-03-10 12:00 Beijing time
var meetingNow = time.Date(2026, 3, 10, 4, 0, 0, 0, time.UTC)

func TestFirstURL(t *testing.T) {
	cases := map[string]string{
		"会议链接：https://meeting.tencent.com/dm/abc123。请准时参加": "https://meeting.tencent.com/dm/abc123",
		"(https://zoom.us/j/123456)":                            "https://zoom.us/j/123456",
		"链接 https://vc.feishu.cn/j/1;密码 2":                      "https://vc.feishu.cn/j/1",
		"HTTPS://Meet.Google.com/abc-defg-hij,":                 "HTTPS://Meet.Google.com/abc-defg-hij",
		"<https://zoom.us/j/9>":                                 "https://zoom.us/j/9",
		"没有链接 meeting.tencent.com/x":                            "",
		"ftp://zoom.us/j/1":                                     "",
		"two links https://a.example/1 and https://b.example/2": "https://a.example/1",
	}
	for in, want := range cases {
		if got := firstURL(in); got != want {
			t.Errorf("firstURL(%q) = %q, want %q", in, got, want)
		}
	}
	long := "https://zoom.us/" + strings.Repeat("a", maxMeetingLinkLen)
	if got := firstURL(long); got != "" {
		t.Errorf("a link longer than %d characters is not filled in (%d)", maxMeetingLinkLen, len(got))
	}
	if got := firstURL("https://zoom.us/" + strings.Repeat("a", maxMeetingLinkLen-len("https://zoom.us/"))); got == "" {
		t.Error("a link of exactly the limit is kept")
	}
}

func TestDetectPlatform(t *testing.T) {
	cases := map[string]string{
		"https://meeting.tencent.com/dm/abc":        "腾讯会议",
		"https://wemeet.qq.com/crm/x":               "腾讯会议",
		"https://meeting.dingtalk.com/j/1":          "钉钉",
		"https://n.dingtalk.com/live":               "钉钉",
		"https://vc.feishu.cn/j/1":                  "飞书",
		"https://foo.feishu.cn/x":                   "飞书",
		"https://x.larksuite.com/x":                 "飞书",
		"https://meet.google.com/abc-defg-hij":      "Google Meet",
		"https://us02web.zoom.us/j/123":             "Zoom",
		"https://ZOOM.US/j/123":                     "Zoom",
		"https://meeting.qq.com/x":                  "企业微信",
		"https://zoom.us:8443/j/1":                  "Zoom",
		"https://example.com/":                      "",
		"https://evil.example/?x=zoom.us":           "",
		"https://evil.example/zoom.us":              "",
		"https://meeting.tencent.com.evil.example/": "",
		"https://zoom.us.evil.example/j/1":          "",
		"https://notzoom.us/j/1":                    "",
		"https://evilfeishu.cn/x":                   "",
		"https://meeting.tencent.com@evil.example/": "",
		"https://evil.example#@zoom.us/":            "",
		"":                                          "",
		"https://[::1":                              "",
	}
	for in, want := range cases {
		if got := detectPlatform(in); got != want {
			t.Errorf("detectPlatform(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMeetingTime(t *testing.T) {
	cases := []struct {
		name, text, at, hint string
	}{
		{"iso", "面试时间 2026-05-15 15:00 请准时", "2026-05-15T15:00:00+08:00", "2026-05-15 15:00"},
		{"slashes", "2026/5/3 9:05", "2026-05-03T09:05:00+08:00", "2026/5/3 9:05"},
		{"chinese date", "时间：2026年5月25日 10:00-11:00", "2026-05-25T10:00:00+08:00", "2026年5月25日 10:00"},
		{"dots and the day marker", "2026.12.1号 18:30", "2026-12-01T18:30:00+08:00", "2026.12.1号 18:30"},
		{"month and day, the year is this year", "5月15日 周五 15:00-16:00", "2026-05-15T15:00:00+08:00", "5月15日 周五 15:00"},
		{"month and day with a full-width colon", "6月2号 晚上 19：30", "2026-06-02T19:30:00+08:00", "6月2号 晚上 19：30"},
		{"month/day", "05/15 15:00", "2026-05-15T15:00:00+08:00", "05/15 15:00"},
		{"the first format wins over the later ones", "5月1日 10:00，2027-02-03 11:00", "2027-02-03T11:00:00+08:00", "2027-02-03 11:00"},
		{"a separator of 15 characters", "2026-05-15" + strings.Repeat("字", 15) + "15:00", "2026-05-15T15:00:00+08:00", "2026-05-15" + strings.Repeat("字", 15) + "15:00"},
	}
	for _, c := range cases {
		at, hint, ok := meetingTime(c.text, meetingNow)
		if !ok || at.Format(time.RFC3339) != c.at || hint != c.hint {
			t.Errorf("%s: got %v %q %v, want %s %q", c.name, at.Format(time.RFC3339), hint, ok, c.at, c.hint)
		}
	}
	for name, text := range map[string]string{
		"nothing":                "你好",
		"no time":                "2026-05-15",
		"february 31st":          "2026-02-31 10:00",
		"february 29th, no leap": "2026-02-29 10:00",
		"month 13":               "13月5日 10:00",
		"day 32":                 "5月32日 10:00",
		"hour 24":                "2026-05-15 24:00",
		"minute 60":              "2026-05-15 10:60",
		"separator too long":     "2026-05-15" + strings.Repeat("字", 16) + "15:00",
		"a digit in between":     "2026-05-15 号码 8 15:00",
		"year out of range":      "0001-05-15 15:00",
		"year far away":          "9999-05-15 15:00",
		"month/day February 30":  "2/30 10:00",
	} {
		if at, hint, ok := meetingTime(text, meetingNow); ok {
			t.Errorf("%s: %q must not give a time, got %v %q", name, text, at, hint)
		}
	}
	// the leap day does exist in a leap year
	if at, _, ok := meetingTime("2028-02-29 10:00", meetingNow); !ok || at.Day() != 29 {
		t.Errorf("a leap day is a date: %v %v", at, ok)
	}
	// an impossible date in the first format falls through to the next format, as in rims
	if at, hint, ok := meetingTime("2026-02-31 10:00 / 3月4日 11:00", meetingNow); !ok || at.Format(time.RFC3339) != "2026-03-04T11:00:00+08:00" || hint != "3月4日 11:00" {
		t.Errorf("fall through: %v %q %v", at, hint, ok)
	}
}

// The year of a date without one comes from the Beijing calendar, not from the server's zone.
func TestMeetingTimeYearIsBeijingYear(t *testing.T) {
	// 2026-12-31 20:00 UTC is already 2027-01-01 in Beijing
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	at, _, ok := meetingTime("1月5日 10:00", now)
	if !ok || at.Year() != 2027 {
		t.Errorf("the year in Beijing is 2027, got %v %v", at, ok)
	}
	at, _, ok = meetingTime("1/5 10:00", time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC))
	if !ok || at.Year() != 2026 {
		t.Errorf("the year in Beijing is still 2026, got %v %v", at, ok)
	}
}

func TestParseInvitation(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name, text string
		want       ParseResult
	}{
		{"tencent invitation", "邀请您参加腾讯会议\n会议时间：2026/05/25 10:00-11:00\n点击链接入会：https://meeting.tencent.com/dm/AbCdEf。",
			ParseResult{MeetingLink: "https://meeting.tencent.com/dm/AbCdEf", MeetingPlatform: "腾讯会议", AppointmentTime: str("2026-05-25T10:00:00+08:00"), RawTimeHint: "2026/05/25 10:00"}},
		{"link only: the explanation", "https://zoom.us/j/123456",
			ParseResult{MeetingLink: "https://zoom.us/j/123456", MeetingPlatform: "Zoom", ScrapeError: noTimeFoundText}},
		{"link of an unknown platform and a time", "https://meet.example.com/room 5月15日 15:00",
			ParseResult{MeetingLink: "https://meet.example.com/room", AppointmentTime: str("2026-05-15T15:00:00+08:00"), RawTimeHint: "5月15日 15:00"}},
		{"time only", "明天不行，5月15日 15:00 可以吗",
			ParseResult{AppointmentTime: str("2026-05-15T15:00:00+08:00"), RawTimeHint: "5月15日 15:00"}},
		{"nothing at all", "你好", ParseResult{}},
		{"a look-alike host is no platform", "https://evil.example/?x=zoom.us 2026-05-15 15:00",
			ParseResult{MeetingLink: "https://evil.example/?x=zoom.us", AppointmentTime: str("2026-05-15T15:00:00+08:00"), RawTimeHint: "2026-05-15 15:00"}},
	}
	for _, c := range cases {
		got := ParseInvitation(c.text, meetingNow)
		same := got.MeetingLink == c.want.MeetingLink && got.MeetingPlatform == c.want.MeetingPlatform &&
			got.RawTimeHint == c.want.RawTimeHint && got.ScrapeError == c.want.ScrapeError &&
			(got.AppointmentTime == nil) == (c.want.AppointmentTime == nil) &&
			(got.AppointmentTime == nil || *got.AppointmentTime == *c.want.AppointmentTime)
		if !same {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
	// a link that is too long is not filled in, and without a link there is nothing to explain
	long := ParseInvitation("https://zoom.us/"+strings.Repeat("a", 600), meetingNow)
	if long.MeetingLink != "" || long.MeetingPlatform != "" || long.ScrapeError != "" {
		t.Errorf("long link: %+v", long)
	}
}

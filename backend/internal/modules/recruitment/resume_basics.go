package recruitment

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ResumeBasics is contact/profile info extracted from resume text via regex
// heuristics, ported from rims-bodao's ai_service.py::_regex_basics. It's
// used as the no-AI baseline for batch import (name/phone dedup key) since
// running a second AI call just for field extraction is out of scope here -
// the existing scoreResume AI call already covers the main AI value-add.
type ResumeBasics struct {
	Name              string
	Phone             string
	Email             string
	YearsOfExperience int
}

var (
	emailRe     = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phoneRe     = regexp.MustCompile(`1[3-9](?:[\s\-]?\d){9}`)
	phoneSepRe  = regexp.MustCompile(`[\s\-]`)
	nameLabelRe = regexp.MustCompile(`(?:姓\s*名|Name)\s*[:：]\s*([\p{Han}A-Za-z.\- ]{2,20})`)
	nameHanRe   = regexp.MustCompile(`^[\p{Han}]{2,6}$`)
	nameLatinRe = regexp.MustCompile(`^[A-Za-z][A-Za-z.\- ]{1,30}$`)
	yearsExpRe  = regexp.MustCompile(`(\d{1,2})\s*年\s*(?:以上)?\s*(?:工作|开发|经验|从业)`)
)

var nameHeaderBan = map[string]struct{}{
	"个人简历": {}, "简历": {}, "Resume": {}, "RESUME": {},
	"Curriculum Vitae": {}, "CV": {}, "求职简历": {},
}

// occupationKeyRe matches common Chinese job title words that would never
// appear in a personal name, used to skip position-title lines in the name
// heuristic.
var occupationKeyRe = regexp.MustCompile(`开发|工程师|经理|总监|设计师?|测试|产品|运维|架构|前端|后端|全栈|算法|数据|分析师?|运营|销售|市场|人事|财务|行政|法务|客服|专员|主管|顾问|研究员`)

// ExtractResumeBasics does a best-effort regex extraction of contact info
// from resume text. It never errors - fields are left empty/zero when not
// found, mirroring rims-bodao's "宁可留空不编造" (leave blank rather than
// guess) philosophy for this kind of extraction.
func ExtractResumeBasics(text string) ResumeBasics {
	basics := ResumeBasics{}

	if m := emailRe.FindString(text); m != "" {
		basics.Email = m
	}
	if m := phoneRe.FindString(text); m != "" {
		basics.Phone = phoneSepRe.ReplaceAllString(m, "")
	}

	if m := nameLabelRe.FindStringSubmatch(text); len(m) > 1 {
		basics.Name = strings.TrimRight(strings.TrimSpace(m[1]), "/|,")
	}
	if basics.Name == "" {
		basics.Name = guessNameFromLines(text)
	}

	if m := yearsExpRe.FindStringSubmatch(text); len(m) > 1 {
		if years, err := strconv.Atoi(m[1]); err == nil {
			basics.YearsOfExperience = years
		}
	}

	return basics
}

// guessNameFromLines scans the first 10 non-blank lines for something that
// looks like a bare name token (skipping obvious resume-title headers),
// matching rims-bodao's fallback when no explicit "姓名:"/"Name:" label exists.
func guessNameFromLines(text string) string {
	lines := strings.Split(text, "\n")
	checked := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		checked++
		if checked > 10 {
			break
		}
		if _, banned := nameHeaderBan[line]; banned {
			continue
		}
		if occupationKeyRe.MatchString(line) {
			continue
		}

		head := line
		if idx := strings.IndexAny(line, "/|｜·,，\t"); idx >= 0 {
			head = line[:idx]
		}
		head = strings.TrimSpace(head)
		head = strings.TrimRight(head, ":：")

		if utf8.RuneCountInString(head) < 2 || utf8.RuneCountInString(head) > 20 {
			continue
		}
		if nameHanRe.MatchString(head) || nameLatinRe.MatchString(head) {
			return head
		}
	}
	return ""
}

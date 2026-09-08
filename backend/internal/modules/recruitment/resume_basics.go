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
	Name              string `json:"name"`
	Phone             string `json:"phone"`
	Email             string `json:"email"`
	YearsOfExperience int    `json:"years_of_experience"`
}

var (
	emailRe = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phoneRe = regexp.MustCompile(`1[3-9](?:[\s\-]?\d){9}`)
	// phoneLabelRe matches an explicitly labeled phone number ("电话:"/"手机:"/
	// "联系电话:"/"Tel:"/"Mobile:") followed by a run of digits/separators, so
	// it can also pick up landlines, "+86 138 xxxx xxxx", or masked-looking
	// formats that phoneRe's bare 11-digit-mobile pattern would miss.
	phoneLabelRe     = regexp.MustCompile(`(?:电\s*话|手\s*机|联系电话|联系方式|Tel|TEL|Mobile|Phone)\s*[:：]\s*([+\d][\d\s\-()（）]{6,19}\d)`)
	phoneSepRe       = regexp.MustCompile(`[\s\-()（）]`)
	fullWidthDigitRe = regexp.MustCompile(`[０-９]`)
	nameLabelRe = regexp.MustCompile(`(?:姓\s*名|Name)\s*[:：]\s*([\p{Han}A-Za-z.\- ]{2,20})`)
	// nameLabelSpacedRe is a fallback for table-cell-style layouts where PDF/
	// DOCX extraction renders "姓名" followed by whitespace instead of a colon
	// ("姓 名 李博 年 龄 27 岁") - a very common Chinese resume template. The
	// non-greedy capture plus trailing \s anchor stops at the first following
	// space, so it doesn't swallow the next field's label/value into the name.
	nameLabelSpacedRe = regexp.MustCompile(`姓\s*名\s+([\p{Han}]{2,6}?)\s`)
	nameHanRe        = regexp.MustCompile(`^[\p{Han}]{2,6}$`)
	nameLatinRe      = regexp.MustCompile(`^[A-Za-z][A-Za-z.\- ]{1,30}$`)
	// yearsExpRe / yearsExpChineseRe allow a short run of filler text between
	// "N年" and the experience keyword ("6年相关工作经验", "6年的信息安全从业经验"),
	// not just immediate adjacency, and yearsExpChineseRe additionally covers
	// Chinese-numeral phrasing ("拥有六年安全从业经验").
	yearsExpRe        = regexp.MustCompile(`(\d{1,2})\s*年半?\s*(?:以上)?[^\n。，,；;]{0,8}?(?:工作|开发|经验|从业)`)
	yearsExpChineseRe = regexp.MustCompile(`([一二三四五六七八九]|十[一二三四五六七八九]?)\s*年半?\s*(?:以上)?[^\n。，,；;]{0,8}?(?:工作|开发|经验|从业)`)
)

var chineseNumWords = map[string]int{
	"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9, "十": 10,
	"十一": 11, "十二": 12, "十三": 13, "十四": 14, "十五": 15, "十六": 16, "十七": 17, "十八": 18, "十九": 19,
}

var nameHeaderBan = map[string]struct{}{
	"个人简历": {}, "简历": {}, "Resume": {}, "RESUME": {},
	"Curriculum Vitae": {}, "CV": {}, "求职简历": {},
}

// sectionHeaderBan are standalone resume section headings (all 4-char Han,
// so they can't collide with real 2-3 char names) that would otherwise be
// mistaken for a candidate name when no explicit "姓名:" label exists.
var sectionHeaderBan = map[string]struct{}{
	"工作经历": {}, "项目经验": {}, "项目经历": {}, "教育背景": {}, "教育经历": {},
	"自我评价": {}, "求职意向": {}, "校园经历": {}, "实习经历": {},
	"培训经历": {}, "个人总结": {}, "专业技能": {}, "技能特长": {},
	"获奖情况": {}, "荣誉奖项": {}, "语言能力": {}, "兴趣爱好": {},
	"基本信息": {}, "个人信息": {},
}

// profileLabelBan are resume profile-field labels (姓名/性别/出生年月...) that
// table-layout PDFs/DOCX commonly emit as a standalone line separate from
// their value (the header row of a table is extracted before the data row),
// so without this ban the label itself - not the actual value next to it -
// gets picked up as the "name". Unlike sectionHeaderBan these are short
// (2-4 char) fixed labels, but none of them collide with plausible Chinese
// personal names, so banning them outright is safe.
var profileLabelBan = map[string]struct{}{
	"姓名": {}, "性别": {}, "民族": {}, "籍贯": {}, "学历": {},
	"出生年月": {}, "出生日期": {}, "生年月": {}, "政治面貌": {}, "婚姻状况": {},
	"身高": {}, "体重": {}, "户籍": {}, "户口": {}, "现居地": {},
	"联系电话": {}, "电子邮箱": {}, "联系方式": {}, "手机号码": {}, "手机号": {},
	"毕业院校": {}, "毕业时间": {}, "工作年限": {}, "期望薪资": {}, "期望城市": {},
	"到岗时间": {}, "健康状况": {},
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
	text = normalizeFullWidthDigits(text)

	if m := emailRe.FindString(text); m != "" {
		basics.Email = m
	}
	if m := phoneLabelRe.FindStringSubmatch(text); len(m) > 1 {
		basics.Phone = normalizePhoneDigits(m[1])
	} else if m := phoneRe.FindString(text); m != "" {
		basics.Phone = phoneSepRe.ReplaceAllString(m, "")
	}

	if m := nameLabelRe.FindStringSubmatch(text); len(m) > 1 {
		basics.Name = strings.TrimRight(strings.TrimSpace(m[1]), "/|,")
	} else if m := nameLabelSpacedRe.FindStringSubmatch(text); len(m) > 1 {
		basics.Name = m[1]
	}
	if basics.Name == "" {
		basics.Name = guessNameFromLines(text)
	}

	if m := yearsExpRe.FindStringSubmatch(text); len(m) > 1 {
		if years, err := strconv.Atoi(m[1]); err == nil {
			basics.YearsOfExperience = years
		}
	} else if m := yearsExpChineseRe.FindStringSubmatch(text); len(m) > 1 {
		if years, ok := chineseNumWords[m[1]]; ok {
			basics.YearsOfExperience = years
		}
	}

	return basics
}

// normalizeFullWidthDigits converts full-width digits (０-９, common in
// resumes typed with a Chinese IME) to their ASCII equivalents so the phone/
// year regexes above - which only match ASCII \d - can see them.
func normalizeFullWidthDigits(s string) string {
	return fullWidthDigitRe.ReplaceAllStringFunc(s, func(r string) string {
		ch := []rune(r)[0]
		return string(rune('0' + (ch - '０')))
	})
}

// normalizePhoneDigits strips separators from a labeled phone match and
// trims a leading country code (+86/86/0086) so the result matches the same
// bare-digit format phoneRe extraction produces, keeping the dedup key
// consistent regardless of which pattern matched.
func normalizePhoneDigits(s string) string {
	digits := phoneSepRe.ReplaceAllString(s, "")
	digits = strings.TrimPrefix(digits, "+")
	if strings.HasPrefix(digits, "0086") && len(digits) == 15 {
		digits = digits[4:]
	} else if strings.HasPrefix(digits, "86") && len(digits) == 13 {
		digits = digits[2:]
	}
	return digits
}

// cleanNameToken strips a line/filename down to the first plausible name
// token by cutting at the first field separator. Resume lines and filenames
// commonly bundle several fields together ("张三 男 本科 高级工程师",
// "张三_男_本科_高级工程师.pdf"), so only the leading token is a name
// candidate; extraSeps lets callers include separators (e.g. "_", "-") that
// are common in filenames but too risky to split on within body text (a
// hyphenated Latin name like "Jean-Paul" would be cut in half).
func cleanNameToken(s, extraSeps string) string {
	head := s
	if idx := strings.IndexAny(head, extraSeps); idx >= 0 {
		head = head[:idx]
	}
	if sp := strings.IndexAny(head, " 　"); sp >= 0 {
		head = head[:sp]
	}
	head = strings.TrimSpace(head)
	head = strings.TrimRight(head, ":：")
	return head
}

// looksLikeName reports whether a cleaned token is plausibly a personal name
// rather than a section heading or job title.
func looksLikeName(head string) bool {
	if _, banned := sectionHeaderBan[head]; banned {
		return false
	}
	if _, banned := profileLabelBan[head]; banned {
		return false
	}
	// The occupation check must run on the cleaned token, not the raw
	// line/filename: "陈世雨 男 本科 sre工程师" contains "工程师" but the name
	// token "陈世雨" does not, and skipping the whole string loses the name.
	if occupationKeyRe.MatchString(head) {
		return false
	}
	if utf8.RuneCountInString(head) < 2 || utf8.RuneCountInString(head) > 20 {
		return false
	}
	return nameHanRe.MatchString(head) || nameLatinRe.MatchString(head)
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

		head := cleanNameToken(line, "/|｜·,，\t")
		if looksLikeName(head) {
			return head
		}
	}
	return ""
}

// NameFromFilename extracts a plausible candidate name from an uploaded
// resume's filename, used as the last-resort fallback when the resume body
// text yields no name (e.g. the name sits in a header image or table cell
// that text extraction misses). Chinese recruiting practice commonly names
// resume files "<姓名>_<性别>_<学历>_<职位>_<公司>.pdf" or the space-separated
// equivalent, so using the raw filename verbatim produces a bundled-field
// string instead of a name. Falls back to the trimmed filename verbatim if
// no plausible name token is found, matching the pre-existing behavior.
func NameFromFilename(filename string) string {
	head := cleanNameToken(filename, "_-/|｜·,，\t")
	if looksLikeName(head) {
		return head
	}
	return strings.TrimSpace(filename)
}

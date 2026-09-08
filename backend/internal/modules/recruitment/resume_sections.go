package recruitment

import (
	"regexp"
	"strings"
)

type resumeSections struct {
	WorkExp   []WorkExperienceItem
	Education *EducationInfo
	Projects  []ProjectItem
}

var (
	workHeaderRe  = regexp.MustCompile(`^(?:工作经[历验]|职业经历|任职经历|工作履历|实习经历)`)
	eduHeaderRe   = regexp.MustCompile(`^(?:教育背景|学历信息|教育经[历历]|学习经历|教育情况)`)
	projHeaderRe  = regexp.MustCompile(`^(?:项目经[历验]|项目介绍|项目经验)`)
	otherHeaderRe = regexp.MustCompile(`^(?:个人信息|联系方式|技能特长|专业技能|自我评价|个人评价|证书奖项|荣誉奖励|语言能力|社会经历|志愿服务|兴趣爱好)`)

	// dateRangeRe's year/month separator includes "-" alongside "."/"/"/"年" -
	// "2024-04 ~ 至今" (ISO-style hyphenated dates) is the most common date
	// format in Chinese resumes, and without it splitByDateRange can't find
	// any date boundaries at all, so a whole "工作经历" section with several
	// jobs collapses into a single WorkExperienceItem instead of being split
	// per job. Start/end are captured directly (rather than splitting the
	// matched string on the range separator) because that separator charset
	// overlaps with "-", which now also appears inside each date token.
	dateRangeRe = regexp.MustCompile(`(\d{4}[./年-]\d{1,2}[月]?)\s*[-–至~]\s*(\d{4}[./年-]\d{1,2}[月]?|至今|present|now)`)
	// companySuffixRe splits a work-history header line (with the date range
	// already stripped) into company + title: "北京南山拓谱科技有限公司 大数据
	// 开发工程师" -> company ends at the first organization-name suffix, and
	// whatever trails it is the title. Left unsplit (whole string as Company)
	// when no known suffix is found, rather than guessing.
	companySuffixRe = regexp.MustCompile(`^(.*?(?:有限责任公司|股份有限公司|有限公司|集团|公司|事务所|银行|研究院|研究所|合伙企业|中心))\s*(.*)$`)
	degreeRe    = regexp.MustCompile(`本科|学士|硕士|研究生|博士|大专|专科|高中|MBA|MFA`)
	schoolRe    = regexp.MustCompile(`[\p{Han}]+(?:大学|学院|高校)`)
	gradYearRe  = regexp.MustCompile(`(\d{4})[年./]?\s*(?:毕业|结业|graduation)`)
	majorRe     = regexp.MustCompile(`专业[：:]\s*(.+)|(.+)专业`)
	numListRe   = regexp.MustCompile(`(?m)^\s*\d+[.、]\s+`)
	blankLineRe = regexp.MustCompile(`\n\s*\n`)
)

func extractResumeSections(text string) resumeSections {
	type rawSection struct {
		kind  string
		lines []string
	}

	isHeader := func(line string) (string, bool) {
		trimmed := strings.TrimSpace(line)
		if len([]rune(trimmed)) > 20 {
			return "", false
		}
		switch {
		case workHeaderRe.MatchString(trimmed):
			return "work", true
		case eduHeaderRe.MatchString(trimmed):
			return "education", true
		case projHeaderRe.MatchString(trimmed):
			return "project", true
		case otherHeaderRe.MatchString(trimmed):
			return "other", true
		}
		return "", false
	}

	var sections []rawSection
	var cur *rawSection
	for _, line := range strings.Split(text, "\n") {
		kind, ok := isHeader(line)
		if ok {
			if cur != nil {
				sections = append(sections, *cur)
			}
			if kind == "other" {
				cur = nil
			} else {
				cur = &rawSection{kind: kind}
			}
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, line)
		}
	}
	if cur != nil {
		sections = append(sections, *cur)
	}

	var result resumeSections
	for _, sec := range sections {
		body := strings.TrimSpace(strings.Join(sec.lines, "\n"))
		switch sec.kind {
		case "work":
			result.WorkExp = parseWorkSection(body)
		case "education":
			result.Education = parseEducationSection(body)
		case "project":
			result.Projects = parseProjectSection(body)
		}
	}
	return result
}

func parseWorkSection(text string) []WorkExperienceItem {
	if text == "" {
		return nil
	}
	entries := splitByDateRange(text)
	var items []WorkExperienceItem
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		item := WorkExperienceItem{Description: entry}
		if m := dateRangeRe.FindStringSubmatch(entry); len(m) > 2 {
			item.StartDate = strings.TrimSpace(m[1])
			item.EndDate = strings.TrimSpace(m[2])
		}
		if firstLine := strings.TrimSpace(strings.SplitN(entry, "\n", 2)[0]); firstLine != "" {
			rest := firstLine
			if loc := dateRangeRe.FindStringIndex(firstLine); loc != nil {
				rest = strings.TrimSpace(firstLine[:loc[0]] + firstLine[loc[1]:])
			}
			if m := companySuffixRe.FindStringSubmatch(rest); len(m) > 2 && m[2] != "" {
				item.Company = strings.TrimSpace(m[1])
				item.Title = strings.TrimSpace(m[2])
			} else {
				item.Company = rest
			}
		}
		items = append(items, item)
	}
	return items
}

func splitByDateRange(text string) []string {
	lines := strings.Split(text, "\n")
	var groups [][]string
	var cur []string
	for _, line := range lines {
		if dateRangeRe.MatchString(line) && len(cur) > 0 {
			groups = append(groups, cur)
			cur = nil
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		groups = append(groups, cur)
	}
	if len(groups) == 0 {
		return []string{text}
	}
	result := make([]string, len(groups))
	for i, g := range groups {
		result[i] = strings.Join(g, "\n")
	}
	return result
}

func parseEducationSection(text string) *EducationInfo {
	if text == "" {
		return nil
	}
	info := &EducationInfo{}
	if m := degreeRe.FindString(text); m != "" {
		info.HighestDegree = m
	}
	if m := schoolRe.FindString(text); m != "" {
		info.School = m
	}
	if m := gradYearRe.FindStringSubmatch(text); len(m) > 1 {
		info.GraduationYear = m[1]
	}
	if m := majorRe.FindStringSubmatch(text); len(m) > 1 {
		for _, g := range m[1:] {
			if g != "" {
				info.Major = strings.TrimSpace(g)
				break
			}
		}
	}
	if info.HighestDegree == "" && info.School == "" {
		return nil
	}
	return info
}

func parseProjectSection(text string) []ProjectItem {
	if text == "" {
		return nil
	}
	var parts []string
	if numListRe.MatchString(text) {
		parts = numListRe.Split(text, -1)
	} else {
		parts = blankLineRe.Split(text, -1)
	}
	var items []ProjectItem
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		name := strings.TrimSpace(strings.SplitN(p, "\n", 2)[0])
		items = append(items, ProjectItem{Name: name, Description: p})
	}
	if len(items) == 0 {
		return []ProjectItem{{Description: text}}
	}
	return items
}


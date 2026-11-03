package employee

import (
	"regexp"
	"strings"
)

// Role text of the people control sheet -> tech stack dictionary names. A role that names no language falls back
// to a default: back end = Java, front end = React + JavaScript + TypeScript.
var (
	// roles that are not development work get no tech stack, even when they mention one ("Java运维", "后端QA").
	nonDevRole = regexp.MustCompile(`(^|[^a-z])(qa|pd|pm|sa|sre|dba|ued)([^a-z]|$)|测试|产品|项目|质量|运维|架构|解决方案|技术支持|网络安全|设计|技术内容`)
	goRole     = regexp.MustCompile(`(^|[^a-z])go([^a-z]|$)`)
	feRole     = regexp.MustCompile(`(^|[^a-z])fe([^a-z]|$)|前端|react`)
	javaRole   = regexp.MustCompile(`java`)
)

// TechStackForRole maps a role of the people control sheet to tech stack names; nil when the role says nothing about
// development (generic "Dev", QA, product, project management, operations ...).
func TechStackForRole(role string) []string {
	r := strings.ToLower(strings.Join(strings.Fields(role), ""))
	if r == "" || nonDevRole.MatchString(r) {
		return nil
	}
	var out []string
	add := func(names ...string) { out = append(out, names...) }
	if strings.Contains(r, "ios") {
		add("iOS")
	}
	if strings.Contains(r, "android") || strings.Contains(r, "安卓") {
		add("Android")
	}
	if strings.Contains(r, "移动") && len(out) == 0 {
		add("iOS", "Android")
	}
	if strings.Contains(r, "数据") || strings.Contains(r, "数仓") || strings.Contains(r, "etl") {
		add("大数据")
	}
	if feRole.MatchString(r) {
		add("React", "JavaScript", "TypeScript")
	}
	if strings.Contains(r, "php") {
		add("PHP")
	}
	if goRole.MatchString(r) {
		add("Go")
	}
	if javaRole.MatchString(r) && !strings.Contains(r, "javascript") {
		add("Java")
	}
	if len(out) == 0 && strings.Contains(r, "后端") {
		add("Java")
	}
	return out
}

// roleNameSuffix marks a row that is the same person as the plain name: "徐凯-TL", "张文博-backup", "孙朋朋（待离职）".
var roleNameSuffix = regexp.MustCompile(`(?i)\s*([-－]\s*(tl|backup)|[（(]\s*待离职\s*[）)])\s*$`)

// NormalizeRoleName drops the suffixes the people control sheet adds to a name so it matches the employee record.
func NormalizeRoleName(name string) string {
	return strings.TrimSpace(roleNameSuffix.ReplaceAllString(strings.TrimSpace(name), ""))
}

// mergeTechStack appends the names the stack lacks (ignoring case); added is what was appended.
func mergeTechStack(stack, names []string) (merged, added []string) {
	merged = append([]string{}, stack...)
	have := make(map[string]bool, len(stack))
	for _, s := range stack {
		have[strings.ToLower(s)] = true
	}
	for _, n := range names {
		if !have[strings.ToLower(n)] {
			have[strings.ToLower(n)] = true
			merged = append(merged, n)
			added = append(added, n)
		}
	}
	return merged, added
}

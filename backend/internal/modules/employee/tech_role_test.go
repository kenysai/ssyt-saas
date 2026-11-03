package employee

import (
	"reflect"
	"testing"
)

func TestTechStackForRole(t *testing.T) {
	fe := []string{"React", "JavaScript", "TypeScript"}
	cases := map[string][]string{
		"Dev-Java":         {"Java"},
		"JAVA":             {"Java"},
		"Java-TL":          {"Java"},
		"GO开发":             {"Go"},
		"GO":               {"Go"},
		"DEV（React）":       fe,
		"DEV（React）-TL":    fe,
		"DEV（PHP）":         {"PHP"},
		"FE":               fe,
		"Dev-FE":           fe,
		"FE-TL":            fe,
		"前端研发工程师":          fe,
		"研发-开发-前端开发":       fe,
		"后端研发工程师":          {"Java"},
		"Dev-后端":           {"Java"},
		"研发-开发-后端开发":       {"Java"},
		"数据开发":             {"大数据"},
		"数仓":               {"大数据"},
		"ETL（数据）":          {"大数据"},
		"Dev-大数据":          {"大数据"},
		"iOS/Android研发工程师": {"iOS", "Android"},
		"ios/Android研发工程师": {"iOS", "Android"},
		"IOS研发工程师":         {"iOS"},
		"安卓开发":             {"Android"},
		"移动端研发-Android":    {"Android"},
		"研发-开发-移动开发":       {"iOS", "Android"},
		"Dev":              nil,
		"全栈":               nil,
		"":                 nil,
		"QA":               nil,
		"QA-TL":            nil,
		"后端QA":             nil,
		"测试工程师-前/后端":       nil,
		"PD":               nil,
		"数据PD":             nil,
		"数据产品":             nil,
		"PM":               nil,
		"SA":               nil,
		"集成架构师":            nil,
		"SRE":              nil,
		"Java运维":           nil,
		"项目管理-业务项目管理-项目管理助理": nil,
	}
	for role, want := range cases {
		if got := TechStackForRole(role); !reflect.DeepEqual(got, want) {
			t.Errorf("%q -> %v, want %v", role, got, want)
		}
	}
}

func TestNormalizeRoleName(t *testing.T) {
	cases := map[string]string{
		"徐凯-TL":      "徐凯",
		"徐凯 - TL":    "徐凯",
		"张文博-backup": "张文博",
		"孙朋朋（待离职）":   "孙朋朋",
		"杨运辉(待离职)":   "杨运辉",
		"张三":         "张三",
		"李四-TL 加":    "李四-TL 加", // only a trailing suffix
	}
	for in, want := range cases {
		if got := NormalizeRoleName(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestMergeTechStack(t *testing.T) {
	merged, added := mergeTechStack([]string{"java", "Vue"}, []string{"Java", "React", "React"})
	if !reflect.DeepEqual(merged, []string{"java", "Vue", "React"}) || !reflect.DeepEqual(added, []string{"React"}) {
		t.Errorf("merged %v added %v", merged, added)
	}
}

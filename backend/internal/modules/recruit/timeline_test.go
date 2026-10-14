package recruit

import (
	"strings"
	"testing"
)

func TestInfoUpdatedContent(t *testing.T) {
	got := infoUpdatedContent([]fieldChange{{"姓名", "张三", "张三丰"}, {"邮箱", "", "a@b.c"}})
	if got != "姓名: 张三 → 张三丰；邮箱: 空 → a@b.c" {
		t.Errorf("got %q", got)
	}
	var many []fieldChange
	for i := 0; i < 8; i++ {
		many = append(many, fieldChange{"字段", "a", "b"})
	}
	got = infoUpdatedContent(many)
	if strings.Count(got, "；") != 5 || !strings.HasSuffix(got, "...") {
		t.Errorf("at most six changes then ...: %q", got)
	}
	if strings.HasSuffix(infoUpdatedContent(many[:6]), "...") {
		t.Error("exactly six changes get no ellipsis")
	}
}

func TestStabilityUpdatedContent(t *testing.T) {
	if stabilityUpdatedContent("") != "(已清空)" {
		t.Error("cleared")
	}
	if stabilityUpdatedContent("稳定") != "稳定" {
		t.Error("short text is kept")
	}
	long := strings.Repeat("字", 130)
	got := stabilityUpdatedContent(long)
	if got != strings.Repeat("字", 120)+"..." {
		t.Errorf("long text is cut at 120 characters: %d", len([]rune(got)))
	}
}

func TestEventContents(t *testing.T) {
	if jobChangedContent("", "后端") != "未关联职位 → 后端" || jobChangedContent("前端", "") != "前端 → 未关联职位" {
		t.Error("job changed")
	}
	if rejectionContent(Rejection{Reason: "薪资差距"}) != "淘汰原因：薪资差距" {
		t.Error("rejection without note")
	}
	if rejectionContent(Rejection{Reason: "薪资差距", Note: "要价高"}) != "淘汰原因：薪资差距；备注：要价高" {
		t.Error("rejection with note")
	}
	if createdContent("王五") != "由 王五 录入" || softDeletedContent("王五") != "由 王五 移入回收站" {
		t.Error("created / deleted")
	}
	if restoredContent("王五", false) != "由 王五 从回收站还原" || restoredContent("王五", true) != "由 王五 从回收站批量还原" {
		t.Error("restored")
	}
	reason, note := "待遇", "想要更高"
	if pooledContent("", nil, nil) != "原岗位：（未关联岗位）；原因：未填写" {
		t.Error("pooled empty")
	}
	if pooledContent("后端", &reason, &note) != "原岗位：后端；原因：待遇；备注：想要更高" {
		t.Error("pooled full")
	}
	got := recommendContent(jobLabel("A组", "前端"), jobLabel("B组", "后端"), "合适")
	if got != "A组 · 前端  →  B组 · 后端。备注：合适" {
		t.Errorf("recommend: %q", got)
	}
	if recommendContent("a", "b", "") != "a  →  b" {
		t.Error("recommend without note")
	}
}

func TestTimelineValueFitsTheColumn(t *testing.T) {
	if n := len([]rune(timelineValue(strings.Repeat("字", 100)))); n != 64 {
		t.Errorf("from/to values are cut to 64 characters, got %d", n)
	}
}

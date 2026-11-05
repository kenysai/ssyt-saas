//go:build integration

package apitest

import (
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// 招聘是团队工作：持有 recruit:* 权限的人看同一个候选人池、同一块看板、同一份面试日历。
// 000045 曾把种子角色 hr 设成 recruit_data_scope='own'，于是两个 HR 同事互相看不见对方录的候选人——看板缺人、
// 日历缺场次，录到重复手机号时 409 也只能说"已被占用"而说不出占用者是谁。000224 把角色改回共享。
func TestTheRecruitPoolIsSharedByEveryoneHoldingRecruitPermission(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "共享组")
	job := env.Job(t, "后端工程师", team)
	hrA := env.CreateUser(t, "t-shared-a", 0, "hr")
	hrB := env.CreateUser(t, "t-shared-b", 0, "hr")

	id := newCandidate(t, env, hrA, "张三", "13800009501", map[string]any{"job_id": job})

	// 候选人管理：同事录入的候选人在列表里
	if got := listNames(t, env, hrB, "?scope=all"); !sameStrings(got, []string{"张三"}) {
		t.Fatalf("hrB 的候选人列表: %v", got)
	}
	// 招聘看板：同一批候选人（看板只列流程中的状态）
	if got := listNames(t, env, hrB, "?status_in=待审,待约面&light=true"); !sameStrings(got, []string{"张三"}) {
		t.Fatalf("hrB 的看板: %v", got)
	}
	// 详情
	want(t, env.Do(t, hrB, "GET", cpath(id, ""), nil), 200)

	// 面试日历：同事约的面试
	iv := putInterview(t, env, id, "2026-06-01T10:00:00Z", "待面试", nil)
	if got := calendarIDs(t, env, hrB, rangePath("2026-06-01T00:00:00Z", "2026-06-02T00:00:00Z", "")); !sameInts(got, []int{iv}) {
		t.Fatalf("hrB 的面试日历: %v", got)
	}

	// 重复的手机号：共享之后 409 能点名占用者（隔离时只会说"该手机号已被占用"）
	wantNamesHolder(t, env.Do(t, hrB, "POST", "/api/candidates", map[string]any{
		"name": "李四", "phone": "13800009501", "resume_text": "resume of 李四"}), id, "张三", "13800009501")
}

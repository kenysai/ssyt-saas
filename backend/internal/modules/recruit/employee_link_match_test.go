package recruit

import (
	"reflect"
	"testing"
	"time"
)

func TestFindDuplicates(t *testing.T) {
	emps := []linkEmployee{
		{ID: 1, No: "E1", Name: "李雷", Status: "active", Phone: "+86 138-0000-0001", CompanyID: 2},
		{ID: 2, No: "E2", Name: "韩梅梅", Status: "resigned", Phone: "13800000002", CompanyID: 3},
		{ID: 3, No: "E3", Name: "王五", Status: "active", Email: " Wang@Example.COM ", CompanyID: 3},
		{ID: 4, No: "E4", Name: "张 伟", Status: "active", CompanyID: 2},
		{ID: 5, No: "E5", Name: "张玮", Status: "active", CompanyID: 2},
		{ID: 6, No: "E6", Name: "张伟", Status: "active", CompanyID: 9},
		{ID: 7, No: "E7", Name: "无关", Status: "active", Phone: "13900000000", CompanyID: 2},
	}
	tests := []struct {
		name string
		in   linkSubject
		want []DuplicateMatch
	}{
		{"phone written with country code and dashes blocks", linkSubject{Name: "路人", Phone: "13800000001", CompanyID: 2},
			[]DuplicateMatch{{Visible: true, EmployeeID: 1, EmployeeNo: "E1", Name: "李雷", Status: "active", Reasons: []string{"phone"}, Block: true}}},
		{"a resigned employee with the same phone only asks to confirm", linkSubject{Name: "路人", Phone: "13800000002", CompanyID: 2},
			[]DuplicateMatch{{Visible: true, EmployeeID: 2, EmployeeNo: "E2", Name: "韩梅梅", Status: "resigned", Reasons: []string{"phone"}}}},
		{"email ignores case and spaces and blocks", linkSubject{Name: "路人", Email: "wang@example.com", CompanyID: 2},
			[]DuplicateMatch{{Visible: true, EmployeeID: 3, EmployeeNo: "E3", Name: "王五", Status: "active", Reasons: []string{"email"}, Block: true}}},
		{"same name and company, whitespace aside, and the same pinyin: confirm",
			linkSubject{Name: "张伟", CompanyID: 2},
			[]DuplicateMatch{
				{Visible: true, EmployeeID: 4, EmployeeNo: "E4", Name: "张 伟", Status: "active", Reasons: []string{"name_company"}},
				{Visible: true, EmployeeID: 5, EmployeeNo: "E5", Name: "张玮", Status: "active", Reasons: []string{"name_pinyin_company"}},
			}},
		{"same name in another company is no match", linkSubject{Name: "张伟", CompanyID: 7}, nil},
		{"no phone, no email, no company: nothing to compare", linkSubject{Name: "李雷"}, nil},
		{"a block comes before a confirm",
			linkSubject{Name: "张伟", Phone: "13800000001", CompanyID: 2},
			[]DuplicateMatch{
				{Visible: true, EmployeeID: 1, EmployeeNo: "E1", Name: "李雷", Status: "active", Reasons: []string{"phone"}, Block: true},
				{Visible: true, EmployeeID: 4, EmployeeNo: "E4", Name: "张 伟", Status: "active", Reasons: []string{"name_company"}},
				{Visible: true, EmployeeID: 5, EmployeeNo: "E5", Name: "张玮", Status: "active", Reasons: []string{"name_pinyin_company"}},
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := findDuplicates(tt.in, emps); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestFindDuplicatesOneEmployeeOneMatchWithEveryReason(t *testing.T) {
	emps := []linkEmployee{{ID: 1, Name: "李雷", Status: "active", Phone: "13800000001", Email: "a@b.c", CompanyID: 2}}
	got := findDuplicates(linkSubject{Name: "李雷", Phone: "13800000001", Email: "A@B.C", CompanyID: 2}, emps)
	if len(got) != 1 || !reflect.DeepEqual(got[0].Reasons, []string{"phone", "email", "name_company"}) || !got[0].Block {
		t.Fatalf("got %+v", got)
	}
}

func TestBuildDraft(t *testing.T) {
	email := "li@example.com"
	onboard := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	wp, project := 7, 45
	cand := &linkRow{Name: "李雷", Phone: "13800000001", Email: &email, BaseCity: "未知", JobTitle: "Go 开发", ProjectID: &project}
	offer := &hireOffer{ID: 88, Position: "", Base: "  上海   浦东 ", CompanyID: 3, WorkplaceID: &wp, OnboardDate: &onboard}

	t.Run("everything usable", func(t *testing.T) {
		d, dropped := buildDraft(cand, offer, draftUsable{Company: true, Workplace: true, Project: true})
		if d.Name != "李雷" || d.Phone != "13800000001" || d.Email != email || d.Position != "Go 开发" ||
			d.CompanyID == nil || *d.CompanyID != 3 || d.WorkplaceID == nil || *d.WorkplaceID != 7 ||
			d.BaseCity != "上海 浦东" || d.HireDate != "2026-11-01" || d.ProjectID == nil || *d.ProjectID != 45 || len(dropped) != 0 {
			t.Fatalf("got %+v dropped %+v", d, dropped)
		}
	})
	t.Run("unusable references are left out and named", func(t *testing.T) {
		d, dropped := buildDraft(cand, offer, draftUsable{Company: true})
		if d.WorkplaceID != nil || d.ProjectID != nil {
			t.Fatalf("got %+v", d)
		}
		want := []DroppedField{{"workplace_id", "workplace_unavailable"}, {"project_id", "project_unavailable"}}
		if !reflect.DeepEqual(dropped, want) {
			t.Fatalf("dropped %+v", dropped)
		}
	})
	t.Run("a deleted company takes its workplace with it", func(t *testing.T) {
		d, dropped := buildDraft(cand, offer, draftUsable{Workplace: true, Project: true})
		if d.CompanyID != nil || d.WorkplaceID != nil || len(dropped) != 2 {
			t.Fatalf("got %+v dropped %+v", d, dropped)
		}
	})
	t.Run("placeholder phone, unknown city, too long base", func(t *testing.T) {
		c := &linkRow{Name: "无号", Phone: PlaceholderPhone, BaseCity: "未知"}
		o := &hireOffer{Position: "PM", CompanyID: 3}
		d, dropped := buildDraft(c, o, draftUsable{Company: true})
		if d.Phone != "" || d.BaseCity != "" || len(dropped) != 0 {
			t.Fatalf("got %+v dropped %+v", d, dropped)
		}
		c.BaseCity = "候选人城市"
		if d, _ = buildDraft(c, o, draftUsable{Company: true}); d.BaseCity != "候选人城市" {
			t.Fatalf("falls back to the candidate's city, got %q", d.BaseCity)
		}
		long := make([]rune, 51)
		for i := range long {
			long[i] = '城'
		}
		o.Base = string(long)
		if d, dropped = buildDraft(c, o, draftUsable{Company: true}); d.BaseCity != "" || len(dropped) != 1 || dropped[0].Field != "base_city" {
			t.Fatalf("got %+v dropped %+v", d, dropped)
		}
	})
}

func TestDefaultMarkOnboarded(t *testing.T) {
	now := time.Date(2026, 11, 1, 20, 0, 0, 0, time.UTC) // 2026-11-02 04:00 in Beijing
	day := func(d int) *time.Time { t := time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC); return &t }
	cases := []struct {
		name   string
		status Status
		onb    *time.Time
		want   bool
	}{
		{"the date has passed", StatusPendingOnboard, day(1), true},
		{"the date is today in Beijing", StatusPendingOnboard, day(2), true},
		{"the date is tomorrow", StatusPendingOnboard, day(3), false},
		{"no date", StatusPendingOnboard, nil, false},
		{"already onboarded needs no change", StatusOnboarded, day(1), false},
	}
	for _, c := range cases {
		if got := defaultMarkOnboarded(c.status, c.onb, now); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

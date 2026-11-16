package report

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestSafeCell(t *testing.T) {
	for in, want := range map[string]string{
		"":                         "",
		"Go 工程师":                   "Go 工程师",
		"=HYPERLINK(\"http://x\")": "'=HYPERLINK(\"http://x\")",
		"+1+1":                     "'+1+1",
		"-2":                       "'-2",
		"@SUM(A1)":                 "'@SUM(A1)",
		"\t=1":                     "'\t=1",
		"\r=1":                     "'\r=1",
		"a=b":                      "a=b",
		" =1":                      " =1", // a leading space is not a formula to a spreadsheet
		"'=already":                "'=already",
		"薪资差距":                     "薪资差距",
	} {
		if got := safeCell(in); got != want {
			t.Errorf("safeCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeTableCoversHeadersAndEveryTextCell(t *testing.T) {
	tb := safeTable(Table{Columns: []string{"=bad", "ok"}, Rows: [][]any{{"=1+1", 5, nil, 3.5}, {"x", "@y", true, "-z"}}})
	if tb.Columns[0] != "'=bad" || tb.Rows[0][0] != "'=1+1" || tb.Rows[1][1] != "'@y" || tb.Rows[1][3] != "'-z" {
		t.Errorf("%+v", tb)
	}
	if tb.Rows[0][1] != 5 || tb.Rows[0][2] != nil || tb.Rows[0][3] != 3.5 || tb.Rows[1][2] != true {
		t.Errorf("numbers, booleans and nils stay as they are: %+v", tb.Rows)
	}
	// negative numbers are numbers, not text: they keep their sign
	if got := safeTable(Table{Rows: [][]any{{-3, -2.5}}}).Rows[0]; got[0] != -3 || got[1] != -2.5 {
		t.Errorf("%v", got)
	}
}

func TestExportTypes(t *testing.T) {
	for _, ty := range exportTypes {
		if !validExportType(ty) {
			t.Errorf("%s", ty)
		}
	}
	for _, bad := range []string{"", "Overview", "overview ", "recruitment_funnel", "employee_allocation", "../x"} {
		if validExportType(bad) {
			t.Errorf("%q is not an export type", bad)
		}
	}
	if len(exportTypes) != 12 {
		t.Errorf("the design lists twelve export types: %d", len(exportTypes))
	}
}

func pf(v float64) *float64 { return &v }

func TestTablesHaveOneRowPerRowOfTheReport(t *testing.T) {
	teams := []TeamPerf{{ProjectTeamID: 1, ProjectTeam: "A", Total: 4, Onboarded: 1, RatePct: 25, AvgCycleDays: 3.5}, {ProjectTeamID: 2, ProjectTeam: "=B", Total: 0}}
	tb := TeamPerformanceTable(teams)
	if len(tb.Rows) != 2 || len(tb.Columns) != len(tb.Rows[0]) || tb.Rows[0][3] != 25.0 {
		t.Errorf("team table: %+v", tb)
	}
	hr := HRPerformanceTable(&HRPerformance{Rows: []HRPerfRow{{UserName: "甲", NewResumes: 3, InterviewPassRatePct: pf(66.7)}, {UserName: "乙"}}})
	if len(hr.Rows) != 2 || len(hr.Columns) != len(hr.Rows[0]) || hr.Rows[0][6] != 66.7 || hr.Rows[1][6] != nil || hr.Rows[1][9] != nil {
		t.Errorf("a rate with nobody to divide is an empty cell: %+v", hr.Rows)
	}
	now := time.Date(2026, 6, 10, 2, 30, 0, 0, time.UTC)
	job, name, src := "Go", "张三", "Boss"
	score, round := 82, 2
	daily := DailyTable(&DailyReport{Date: "2026-06-10",
		NewResumeCandidates: []DayCandidate{{CandidateID: 1, Name: name, Phone: "13800000000", JobTitle: &job, Source: &src, AIScore: &score}},
		PendingCandidates:   []DayCandidate{{Name: name, Phone: "p", Interviewer: &name, Round: &round, AppointmentTime: &now}},
		NoShowCandidates:    []DayCandidate{{Name: name, Phone: "p"}, {Name: name, Phone: "p"}}})
	if len(daily.Rows) != 4 || len(daily.Columns) != len(daily.Rows[0]) || daily.Rows[1][8] != "2026-06-10 10:30" || daily.Rows[0][0] != "新增简历" || daily.Rows[3][0] != "爽约" {
		t.Errorf("daily: %+v", daily.Rows)
	}
	for _, row := range daily.Rows {
		if len(row) != len(daily.Columns) {
			t.Errorf("a row of %d cells under %d headers: %v", len(row), len(daily.Columns), row)
		}
	}
	weekly := WeeklyTable(&WeeklyReport{WeekStart: "2026-06-01", TotalNewResumes: 5, Funnel: funnelFromCounts(5, 3, 2, 1), TeamPerformance: teams,
		DailyResumesTrend: make([]TrendDay, 7), Signals: []Signal{{Code: SignalIntakeDrop, Cur: 2, Base: 10}}})
	if want := 3 + 4 + 2 + 7 + 4 + 1; len(weekly.Rows) != want || weekly.Sheet != "周报 2026-06-01" {
		t.Errorf("weekly: %d rows, want %d", len(weekly.Rows), want)
	}
	monthly := MonthlyTable(&MonthlyReport{Month: "2026-06", AvgCycleDaysByJob: []JobCycle{{JobTitle: "Go", ProjectTeam: "A", AvgDays: 3}},
		SalaryDistribution: []BucketCount{{SalaryUnder15, 1}, {SalaryUnset, 2}}, ExperienceDistribution: []BucketCount{{ExpFresh, 3}}, TeamPerformance: teams})
	if want := 4 + 1 + 2 + 1 + 2; len(monthly.Rows) != want || monthly.Rows[5][1] != "<15K" || monthly.Rows[7][1] != "应届/未填" {
		t.Errorf("monthly: %d rows (want %d): %v", len(monthly.Rows), want, monthly.Rows)
	}
	cands := FunnelCandidatesTable(&FunnelCandidatePage{Items: []FunnelCandidate{{Name: "x", Phone: "1", CurrentStatus: "待审", BaseCity: "上海"}}})
	if len(cands.Rows) != 1 || cands.Rows[0][3] != nil {
		t.Errorf("a person without a vacancy has an empty cell: %+v", cands.Rows)
	}
	// the Base地 of a row is what the screen shows: the dictionary's name when the row carries a code, else the text
	coded := FunnelCandidatesTable(&FunnelCandidatePage{Items: []FunnelCandidate{
		{Name: "coded", Phone: "1", BaseCity: "", DistrictName: "浙江 / 杭州"},
		{Name: "typed", Phone: "2", BaseCity: "伦敦"},
	}})
	if coded.Rows[0][4] != "浙江 / 杭州" || coded.Rows[1][4] != "伦敦" {
		t.Errorf("the city column: %+v", coded.Rows)
	}
	cycle := TimeToHireTable(&TimeToHire{Total: DayStats{N: 4, AvgDays: 8}, Segments: segmentStats(nil), Groups: []CycleGroup{{Label: "Go", Total: DayStats{N: 2}, Segments: segmentStats(nil)}}})
	if len(cycle.Rows) != 2 || len(cycle.Columns) != len(cycle.Rows[0]) || len(cycle.Rows[1]) != len(cycle.Columns) {
		t.Errorf("time to hire: %+v", cycle)
	}
	iv := InterviewsTable(&InterviewAnalysis{GroupBy: GroupRound, Groups: []InterviewGroup{{Key: "1"}, {Key: "4"}}})
	if len(iv.Rows) != 3 || iv.Rows[1][0] != "第 1 轮" || iv.Rows[2][0] != "第 4 轮及以上" {
		t.Errorf("interviews: %v", iv.Rows)
	}
	offers := OffersTable(&OfferAnalysis{Groups: []OfferGroup{{Label: "Go"}}, DeclineReasons: []ReasonCount{{"", 2}}, RejectReasons: []ReasonCount{{"技能不匹配", 1}}})
	if len(offers.Rows) != 4 || offers.Rows[2][1] != "未填写" || offers.Rows[2][8] != 2 || offers.Rows[3][0] != "淘汰原因" {
		t.Errorf("offers: %v", offers.Rows)
	}
	for _, row := range offers.Rows {
		if len(row) != len(offers.Columns) {
			t.Errorf("a row of %d cells under %d headers: %v", len(row), len(offers.Columns), row)
		}
	}
	sources := SourcesTable(&SourceAnalysis{Rows: []SourceRow{{Source: "Boss", Kind: SourceNamed, Intake: 2}, {Kind: SourceUnfilled}, {Kind: SourceOther}}})
	if len(sources.Rows) != 3 || sources.Rows[1][0] != "未填写" || sources.Rows[2][0] != "其他渠道" {
		t.Errorf("sources: %v", sources.Rows)
	}
	jobs := JobsTable(&JobAnalysis{Rows: []JobRow{{Title: "=HYPERLINK(1)", StatusCounts: make([]StatusCount, 7), Flags: []string{FlagStalled, FlagNoActive}}}})
	if len(jobs.Rows) != 1 || len(jobs.Rows[0]) != len(jobs.Columns) || jobs.Rows[0][len(jobs.Columns)-2] != "候选人停滞、无在手候选人" {
		t.Errorf("jobs: %v %v", jobs.Columns, jobs.Rows)
	}
	ov := OverviewTable(&Overview{Funnel: funnelFromCounts(4, 3, 2, 1), StatusDistribution: []StatusCount{{"待审", 3}, {"淘汰", 1}}})
	if want := 10 + 4 + 2; len(ov.Rows) != want || ov.Rows[len(ov.Rows)-2][3] != 75.0 {
		t.Errorf("overview: %d rows (want %d): %v", len(ov.Rows), want, ov.Rows)
	}
}

// A file built from a table that came through safeTable has no cell that starts as a formula, in either format.
func TestExportFilesHaveNoFormulaCells(t *testing.T) {
	tb := safeTable(Table{Sheet: "x", Columns: []string{"职位", "数"}, Rows: [][]any{{"=HYPERLINK(\"http://evil\",\"x\")", 1}, {"+cmd|' /C calc'!A0", 2}, {"普通", 3}}})
	csvData, err := BuildCSV(tb)
	if err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(csvData, []byte{0xEF, 0xBB, 0xBF}))).ReadAll()
	if err != nil || len(recs) != 4 {
		t.Fatalf("%v %v", recs, err)
	}
	for _, rec := range recs[1:] {
		if strings.ContainsAny(rec[0][:1], "=+-@") {
			t.Errorf("csv cell %q starts as a formula", rec[0])
		}
	}
	xl, err := BuildXLSX(tb)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(xl))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for r := 2; r <= 4; r++ {
		cell, _ := excelize.CoordinatesToCellName(1, r)
		v, _ := f.GetCellValue("x", cell)
		if strings.ContainsAny(v[:1], "=+-@") {
			t.Errorf("xlsx cell %s %q starts as a formula", cell, v)
		}
		if formula, _ := f.GetCellFormula("x", cell); formula != "" {
			t.Errorf("xlsx cell %s holds a formula: %q", cell, formula)
		}
	}
}

func TestFunnelCandidatesTableSaysWhenItIsCut(t *testing.T) {
	p := &FunnelCandidatePage{Items: []FunnelCandidate{{Name: "甲"}}, Total: 3}
	rows := FunnelCandidatesTable(p).Rows
	if len(rows) != 2 || rows[1][0] != "（仅导出前 1 条，共 3 条）" {
		t.Errorf("a cut list ends with a note: %v", rows)
	}
	p.Total = 1
	if rows := FunnelCandidatesTable(p).Rows; len(rows) != 1 {
		t.Errorf("a whole list has no note: %v", rows)
	}
}

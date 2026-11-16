package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/bizdate"
)

// The export of the recruitment reports: every tab of the page can be downloaded as xlsx or csv. The file is made from
// the same report the screen shows (same scope, same numbers) and goes straight back as the answer; it is not
// written to the export directory, whose file names can be guessed and whose download needs another permission
// (report:view) than the one that allows these reports (recruit:report). The strings of a cell can come from users
// (vacancy and team names, sources, reasons) and some spreadsheet programs run a cell that starts with "=", "+",
// "-" or "@" as a formula, so every text cell is made safe first (safeCell).

// The export types, one per tab or table of the page.
const (
	exportOverview        = "overview"
	exportTeamPerformance = "team_performance"
	exportHRPerformance   = "hr_performance"
	exportDaily           = "daily"
	exportWeekly          = "weekly"
	exportMonthly         = "monthly"
	exportFunnelCds       = "funnel_candidates"
	exportTimeToHire      = "time_to_hire"
	exportInterviews      = "interviews"
	exportOffers          = "offers"
	exportSources         = "sources"
	exportJobs            = "jobs"

	// exportFunnelCandidates is the type whose export shows names and phone numbers: it needs recruit:view as well.
	exportFunnelCandidates = exportFunnelCds

	// exportMaxRows bounds the people of a funnel list in one file.
	exportMaxRows = 5000
)

var exportTypes = []string{exportOverview, exportTeamPerformance, exportHRPerformance, exportDaily, exportWeekly, exportMonthly,
	exportFunnelCds, exportTimeToHire, exportInterviews, exportOffers, exportSources, exportJobs}

func validExportType(t string) bool {
	for _, x := range exportTypes {
		if x == t {
			return true
		}
	}
	return false
}

// safeCell makes a text safe to open in a spreadsheet: one that starts with a character a spreadsheet reads as the
// start of a formula gets a quote in front. A csv reader shows it as nothing; in xlsx, where the cell is a text cell anyway, it shows as a
// literal quote. That is kept on purpose: the same file is often re-saved as csv or pasted elsewhere, where the guard matters.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// SafeTable makes a table safe to open in a spreadsheet (every text cell and the headers), for the exports that
// live in other modules and build their own table.
func SafeTable(t Table) Table { return safeTable(t) }

// safeTable makes every text cell (and the headers) of the table safe.
func safeTable(t Table) Table {
	for i, c := range t.Columns {
		t.Columns[i] = safeCell(c)
	}
	for _, row := range t.Rows {
		for i, v := range row {
			if s, ok := v.(string); ok {
				row[i] = safeCell(s)
			}
		}
	}
	return t
}

// pctCell is a rate for a cell: the number, or an empty cell for "no one to divide by".
func pctCell(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

// The words of the files are Chinese, like the existing report exports (the screen translates; a file is one language).
var (
	stageLabels  = map[string]string{StageIntake: "简历入库", StageInterview: "进入面试", StageOffer: "待录用", StageOnboarded: "成功入职"}
	salaryLabels = map[string]string{SalaryUnder15: "<15K", Salary15to25: "15-25K", Salary25to35: "25-35K", SalaryOver35: "≥35K", SalaryUnset: "未填写"}
	expLabels    = map[string]string{ExpFresh: "应届/未填", Exp1to2: "1-2 年", Exp3to4: "3-4 年", Exp5to7: "5-7 年", Exp8Plus: "8 年+"}
	segLabels    = map[string]string{SegIntakeToInterview: "入库→首次面试", SegInterviewToOffer: "首次面试→Offer 发出", SegOfferToAccept: "Offer 发出→接受", SegAcceptToOnboard: "接受→入职"}
	flagLabels   = map[string]string{FlagNoActive: "无在手候选人", FlagStalled: "候选人停滞", FlagReviewBacklog: "待审积压", FlagOfferWaiting: "Offer 久未回复", FlagOnboardOverdue: "入职逾期", FlagFullButOpen: "已招满仍在招"}
	signalLabels = map[string]string{SignalInterviewPassLow: "面试通过率偏低", SignalNoShowHigh: "面试爽约率偏高", SignalOfferAcceptLow: "Offer 接受率偏低", SignalIntakeDrop: "简历入库量下降"}
)

func reasonLabel(r string) string {
	if r == "" {
		return "未填写"
	}
	return r
}

// long is a table of blocks: a category, a name, a number and a rate, for the reports that are several small tables.
type long struct{ rows [][]any }

func (l *long) add(category, name string, value any, pct any) {
	l.rows = append(l.rows, []any{category, name, value, pct})
}

func (l *long) table(sheet string) Table {
	return Table{Sheet: sheet, Columns: []string{"分类", "项目", "数值", "比例(%)"}, Rows: l.rows}
}

func teamRows(l *long, category string, teams []TeamPerf) {
	for _, t := range teams {
		l.add(category, t.ProjectTeam+" 入职/入库", fmt.Sprintf("%d/%d", t.Onboarded, t.Total), t.RatePct)
	}
}

func funnelRows(l *long, funnel []FunnelStage) {
	for _, f := range funnel {
		l.add("漏斗", stageLabels[f.Stage], f.Count, f.RatePct)
	}
}

func signalRows(l *long, signals []Signal) {
	for _, s := range signals {
		l.add("异常信号", signalLabels[s.Code], s.Cur, s.Base)
	}
}

// OverviewTable is the dashboard: the figures, the funnel and the status distribution.
func OverviewTable(o *Overview) Table {
	var l long
	k := o.KPI
	for _, kv := range []struct {
		name string
		v    int
	}{{"在招职位", k.OpenJobs}, {"近 30 天入库简历", k.RecentResumes30d}, {"待面试场次", k.PendingInterviewSlots}, {"面试中候选人", k.InterviewingCandidates},
		{"累计入职", k.TotalOnboarded}, {"待回复的 Offer", k.OffersAwaitingDecision}, {"待入职：已逾期", k.Onboarding.Overdue}, {"待入职：7 天内", k.Onboarding.Within7},
		{"待入职：日期待定", k.Onboarding.NoDate}, {"待入职：合计", k.Onboarding.Total}} {
		l.add("指标", kv.name, kv.v, nil)
	}
	funnelRows(&l, o.Funnel)
	total := 0
	for _, s := range o.StatusDistribution {
		total += s.Count
	}
	for _, s := range o.StatusDistribution {
		l.add("状态分布", s.Status, s.Count, pct1(s.Count, total))
	}
	return l.table("概览")
}

// TeamPerformanceTable is the project-team table of the overview.
func TeamPerformanceTable(teams []TeamPerf) Table {
	t := Table{Sheet: "项目组效能", Columns: []string{"项目组", "入库人数", "入职人数", "入职率(%)", "平均招聘周期(天)"}, Rows: [][]any{}}
	for _, p := range teams {
		t.Rows = append(t.Rows, []any{p.ProjectTeam, p.Total, p.Onboarded, p.RatePct, p.AvgCycleDays})
	}
	return t
}

// HRPerformanceTable is the recruiters' efficiency table.
func HRPerformanceTable(h *HRPerformance) Table {
	t := Table{Sheet: "HR 人效", Rows: [][]any{}, Columns: []string{"姓名", "新增简历", "其中储备库", "安排面试", "面试通过", "面试未通过", "面试通过率(%)",
		"发出 Offer", "入职", "简历入职转化率(%)", "在手候选人", "待审", "停滞"}}
	for _, r := range h.Rows {
		t.Rows = append(t.Rows, []any{r.UserName, r.NewResumes, r.NewResumesPool, r.InterviewsScheduled, r.InterviewsPassed, r.InterviewsFailed, pctCell(r.InterviewPassRatePct),
			r.OffersSent, r.Onboarded, pctCell(r.ResumeToOnboardRatePct), r.ActiveCandidates, r.PendingReview, r.StaleCandidates})
	}
	return t
}

func beijing(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.In(bizdate.Zone).Format("2006-01-02 15:04")
}

func strCell(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func intCell(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

// DailyTable lists the people of the day: the resumes that came in, the interviews still to be held and the
// no-shows, one row each.
func DailyTable(d *DailyReport) Table {
	t := Table{Sheet: "日报 " + d.Date, Columns: []string{"类别", "姓名", "手机号", "职位", "来源", "AI 评分", "面试官", "轮次", "面试时间(北京时间)"}, Rows: [][]any{}}
	for _, c := range d.NewResumeCandidates {
		t.Rows = append(t.Rows, []any{"新增简历", c.Name, c.Phone, strCell(c.JobTitle), strCell(c.Source), intCell(c.AIScore), nil, nil, nil})
	}
	for _, c := range d.PendingCandidates {
		t.Rows = append(t.Rows, []any{"待面试", c.Name, c.Phone, strCell(c.JobTitle), nil, nil, strCell(c.Interviewer), intCell(c.Round), beijing(c.AppointmentTime)})
	}
	for _, c := range d.NoShowCandidates {
		t.Rows = append(t.Rows, []any{"爽约", c.Name, c.Phone, strCell(c.JobTitle), nil, nil, strCell(c.Interviewer), intCell(c.Round), beijing(c.AppointmentTime)})
	}
	return t
}

// WeeklyTable is the weekly report in blocks.
func WeeklyTable(w *WeeklyReport) Table {
	var l long
	l.add("汇总", "新增简历", w.TotalNewResumes, nil)
	l.add("汇总", "其中职位简历", w.TotalNewPipeline, nil)
	l.add("汇总", "其中储备库", w.TotalNewPool, nil)
	funnelRows(&l, w.Funnel)
	teamRows(&l, "项目组", w.TeamPerformance)
	for _, d := range w.DailyResumesTrend {
		l.add("每日新增简历", d.Date, d.Count, nil)
	}
	l.add("面试轮次", "第 1 轮", w.InterviewBreakdown.Round1, nil)
	l.add("面试轮次", "第 2 轮", w.InterviewBreakdown.Round2, nil)
	l.add("面试轮次", "第 3 轮", w.InterviewBreakdown.Round3, nil)
	l.add("面试轮次", "更高轮", w.InterviewBreakdown.Round4Plus, nil)
	signalRows(&l, w.Signals)
	return l.table("周报 " + w.WeekStart)
}

// MonthlyTable is the monthly report in blocks.
func MonthlyTable(m *MonthlyReport) Table {
	var l long
	l.add("汇总", "新增简历", m.TotalNewResumes, nil)
	l.add("汇总", "其中职位简历", m.TotalNewPipeline, nil)
	l.add("汇总", "其中储备库", m.TotalNewPool, nil)
	l.add("汇总", "入职", m.TotalOnboarded, nil)
	for _, j := range m.AvgCycleDaysByJob {
		l.add("各职位平均招聘周期(天)", j.JobTitle+"（"+j.ProjectTeam+"）", j.AvgDays, nil)
	}
	for _, b := range m.SalaryDistribution {
		l.add("期望薪资分布", salaryLabels[b.Bucket], b.Count, nil)
	}
	for _, b := range m.ExperienceDistribution {
		l.add("工作年限分布", expLabels[b.Bucket], b.Count, nil)
	}
	teamRows(&l, "项目组", m.TeamPerformance)
	signalRows(&l, m.Signals)
	return l.table("月报 " + m.Month)
}

// FunnelCandidatesTable lists the people of a funnel level.
func FunnelCandidatesTable(p *FunnelCandidatePage) Table {
	t := Table{Sheet: "漏斗明细", Columns: []string{"姓名", "手机号", "当前状态", "职位", "Base 城市"}, Rows: [][]any{}}
	for _, c := range p.Items {
		t.Rows = append(t.Rows, []any{c.Name, c.Phone, c.CurrentStatus, strCell(c.JobTitle), funnelBaseCity(c)})
	}
	if p.Total > len(p.Items) { // the file holds the first rows only: say so, so that nobody takes it for the whole list
		t.Rows = append(t.Rows, []any{fmt.Sprintf("（仅导出前 %d 条，共 %d 条）", len(p.Items), p.Total), nil, nil, nil, nil})
	}
	return t
}

// funnelBaseCity words the Base地 of one row of the list the way the screen does: the dictionary's name when the
// row carries a code ("浙江 / 杭州"), else the city that was typed.
func funnelBaseCity(c FunnelCandidate) string {
	if c.DistrictName != "" {
		return c.DistrictName
	}
	return c.BaseCity
}

func statsRow(label string, total DayStats, segs []CycleSegment) []any {
	row := []any{label, total.N, total.AvgDays, total.Median, total.P90}
	for _, s := range segs {
		row = append(row, s.AvgDays)
	}
	return row
}

// TimeToHireTable is the hiring cycle: the total row, then one row per group.
func TimeToHireTable(h *TimeToHire) Table {
	cols := []string{"分组", "入职人数", "平均周期(天)", "中位数(天)", "P90(天)"}
	for _, k := range cycleSegmentOrder {
		cols = append(cols, segLabels[k]+" 平均(天)")
	}
	t := Table{Sheet: "招聘周期", Columns: cols, Rows: [][]any{statsRow("合计", h.Total, h.Segments)}}
	for _, g := range h.Groups {
		t.Rows = append(t.Rows, statsRow(reasonLabel(g.Label), g.Total, g.Segments))
	}
	return t
}

func interviewRow(label string, c InterviewCounts) []any {
	return []any{label, c.Pass, c.Fail, c.NoShow, c.Hold, c.Pending, pctCell(c.PassRatePct), pctCell(c.NoShowRatePct)}
}

// InterviewsTable is the interview analysis: the total row, then one row per group.
func InterviewsTable(a *InterviewAnalysis) Table {
	t := Table{Sheet: "面试分析", Columns: []string{"分组", "通过", "未通过", "爽约", "待定", "待面试", "通过率(%)", "爽约率(%)"}, Rows: [][]any{interviewRow("合计", a.Totals)}}
	for _, g := range a.Groups {
		label := g.Label
		if a.GroupBy == GroupRound {
			label = "第 " + g.Key + " 轮"
			if g.Key == "4" {
				label = "第 4 轮及以上"
			}
		}
		t.Rows = append(t.Rows, interviewRow(reasonLabel(label), g.InterviewCounts))
	}
	return t
}

func offerRow(category, name string, c OfferCounts) []any {
	return []any{category, name, c.Sent, c.Accepted, c.Declined, c.Withdrawn, c.Awaiting, pctCell(c.AcceptRatePct), nil}
}

// OffersTable is the offer analysis: the total, the groups, and the reasons (the count in the last column).
func OffersTable(a *OfferAnalysis) Table {
	t := Table{Sheet: "Offer 分析", Columns: []string{"类别", "名称", "发出", "接受", "拒绝", "撤回", "待回复", "接受率(%)", "人数"}, Rows: [][]any{offerRow("合计", "合计", a.Totals)}}
	for _, g := range a.Groups {
		t.Rows = append(t.Rows, offerRow("分组", reasonLabel(g.Label), g.OfferCounts))
	}
	for _, r := range a.DeclineReasons {
		t.Rows = append(t.Rows, []any{"Offer 拒绝原因", reasonLabel(r.Reason), nil, nil, nil, nil, nil, nil, r.Count})
	}
	for _, r := range a.RejectReasons {
		t.Rows = append(t.Rows, []any{"淘汰原因", reasonLabel(r.Reason), nil, nil, nil, nil, nil, nil, r.Count})
	}
	return t
}

// SourcesTable is the source table.
func SourcesTable(s *SourceAnalysis) Table {
	t := Table{Sheet: "来源分析", Columns: []string{"渠道", "入库", "进入面试", "待录用", "入职", "入职率(%)"}, Rows: [][]any{}}
	for _, r := range s.Rows {
		name := r.Source
		switch r.Kind {
		case SourceUnfilled:
			name = "未填写"
		case SourceOther:
			name = "其他渠道"
		}
		t.Rows = append(t.Rows, []any{name, r.Intake, r.Interview, r.Offer, r.Onboarded, pctCell(r.RatePct)})
	}
	return t
}

// JobsTable is the job view.
func JobsTable(j *JobAnalysis) Table {
	cols := []string{"职位", "项目组", "状态", "招聘人数", "已入职", "完成度(%)", "已开放天数"}
	for _, st := range statusWords {
		cols = append(cols, st)
	}
	cols = append(cols, "停滞", "关注标记", "关注分")
	t := Table{Sheet: "职位视图", Columns: cols, Rows: [][]any{}}
	for _, r := range j.Rows {
		row := []any{r.Title, r.ProjectTeam, r.Status, r.Headcount, r.Onboarded, r.FillPct, r.OpenDays}
		for _, sc := range r.StatusCounts {
			row = append(row, sc.Count)
		}
		var flags []string
		for _, f := range r.Flags {
			flags = append(flags, flagLabels[f])
		}
		row = append(row, r.StaleCount, strings.Join(flags, "、"), r.AttentionScore)
		t.Rows = append(t.Rows, row)
	}
	return t
}

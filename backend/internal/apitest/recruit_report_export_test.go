//go:build integration

package apitest

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/xuri/excelize/v2"
)

const exportBase = "/api/reports/recruitment/export"

// csvRows reads the body of a CSV export (a BOM, then the header and the rows).
func csvRows(t *testing.T, r *testutil.Resp) [][]string {
	t.Helper()
	want(t, r, 200)
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(r.Body, []byte{0xEF, 0xBB, 0xBF}))).ReadAll()
	if err != nil {
		t.Fatalf("csv: %v\n%s", err, r.Body)
	}
	return recs
}

// xlsxRows reads the first sheet of an xlsx export.
func xlsxRows(t *testing.T, r *testutil.Resp) [][]string {
	t.Helper()
	want(t, r, 200)
	f, err := excelize.OpenReader(bytes.NewReader(r.Body))
	if err != nil {
		t.Fatalf("xlsx: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func exportCSV(t *testing.T, env *testutil.Env, who testutil.Identity, query string) [][]string {
	t.Helper()
	return csvRows(t, env.Do(t, who, "GET", exportBase+"?format=csv&"+query, nil))
}

// A file is the report the screen shows: the same rows, in both formats, as an attachment, and not kept anywhere.
func TestExportMatchesTheReportInBothFormats(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	kit(t, env, "t-rep-own-a", job)
	kit(t, env, "t-rep-own-b", job)
	rng := "date_to=" + tomorrow()
	filesBefore, _ := os.ReadDir(filepath.Join(env.StorageDir, "exports")) // other tests' old exports are there

	count := func(path, key string) int { return len(repGet(t, env, testutil.Admin, path)[key].([]any)) }
	daily := repGet(t, env, testutil.Admin, "/daily")
	dailyRows := len(daily["new_resume_candidates"].([]any)) + len(daily["pending_candidates"].([]any)) + len(daily["no_show_candidates"].([]any))
	interviews := repGet(t, env, testutil.Admin, "/interviews?"+rng)
	offers := repGet(t, env, testutil.Admin, "/offers?"+rng)
	cycle := repGet(t, env, testutil.Admin, "/time-to-hire")
	cases := []struct {
		typ, extra string
		rows       int // the rows under the header
	}{
		{"overview", "", 10 + 4 + 7},
		{"team_performance", "", count("/overview", "team_performance")},
		{"hr_performance", "", count("/hr-performance", "rows")},
		{"daily", "", dailyRows},
		{"funnel_candidates", "&stage=interview", int(num(t, repGet(t, env, testutil.Admin, "/funnel-candidates?stage=interview"), "total"))},
		{"time_to_hire", "&group_by=job", 1 + len(cycle["groups"].([]any)) + 1}, // the total and the one vacancy's group
		{"interviews", "&" + rng, 1 + len(interviews["groups"].([]any))},
		{"offers", "&" + rng, 1 + len(offers["groups"].([]any)) + len(offers["decline_reasons"].([]any)) + len(offers["reject_reasons"].([]any))},
		{"sources", "", count("/sources", "rows")},
		{"jobs", "", count("/jobs", "rows")},
	}
	for _, c := range cases {
		path := exportBase + "?type=" + c.typ + c.extra
		r := env.Do(t, testutil.Admin, "GET", path+"&format=csv", nil)
		rows := csvRows(t, r)
		if len(rows)-1 != c.rows {
			t.Errorf("%s: %d rows in the csv, the report has %d", c.typ, len(rows)-1, c.rows)
		}
		for i, row := range rows {
			if len(row) != len(rows[0]) {
				t.Errorf("%s: row %d has %d cells under %d headers", c.typ, i, len(row), len(rows[0]))
			}
		}
		if cd := r.Header.Get("Content-Disposition"); !regexp.MustCompile(`^attachment; filename="recruit-` + c.typ + `-\d{8}\.csv"$`).MatchString(cd) {
			t.Errorf("%s: Content-Disposition %q", c.typ, cd)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") || r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: headers %v", c.typ, r.Header)
		}
		x := env.Do(t, testutil.Admin, "GET", path, nil) // xlsx is the default
		if got := xlsxRows(t, x); len(got) != len(rows) {
			t.Errorf("%s: %d rows in the xlsx, %d in the csv", c.typ, len(got), len(rows))
		}
		if ct := x.Header.Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" || !strings.HasSuffix(x.Header.Get("Content-Disposition"), `.xlsx"`) {
			t.Errorf("%s: xlsx headers %v", c.typ, x.Header)
		}
	}
	// the weekly and monthly reports and the figures in them
	wk := exportCSV(t, env, testutil.Admin, "type=weekly&week_start="+time.Now().Format("2006-01-02"))
	if len(wk) < 3+4+7+4 {
		t.Errorf("weekly: %d rows", len(wk))
	}
	if mo := exportCSV(t, env, testutil.Admin, "type=monthly"); len(mo) < 4+7+4 {
		t.Errorf("monthly: %d rows", len(mo))
	}
	// the numbers are the screen's
	ov := exportCSV(t, env, testutil.Admin, "type=overview")
	found := map[string]string{}
	for _, r := range ov[1:] {
		found[r[0]+"/"+r[1]] = r[2]
	}
	if found["指标/在招职位"] != "1" || found["漏斗/简历入库"] != "8" || found["漏斗/成功入职"] != "2" || found["状态分布/已入职"] != "2" {
		t.Errorf("overview numbers: %v", found)
	}
	// nothing is written to the directory of the older exports: a file with a name anybody could guess would hold names
	if entries, _ := os.ReadDir(filepath.Join(env.StorageDir, "exports")); len(entries) != len(filesBefore) {
		t.Errorf("the export left %d files behind", len(entries)-len(filesBefore))
	}
}

// A cell that starts as a formula is made text in both formats: the names of vacancies, teams, sources and reasons are
// typed by users.
func TestExportCellsCannotBeFormulas(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, `-2+3`)
	for _, title := range []string{`=HYPERLINK("http://evil.example","click")`, `+cmd|' /C calc'!A0`, `@SUM(1+1)`, "安全职位"} {
		env.Job(t, title, team)
	}
	rows := exportCSV(t, env, testutil.Admin, "type=jobs&status=all")
	byTitle := map[string]string{}
	for _, r := range rows[1:] {
		byTitle[r[0]] = r[1]
	}
	for _, evil := range []string{`'=HYPERLINK("http://evil.example","click")`, `'+cmd|' /C calc'!A0`, `'@SUM(1+1)`} {
		if _, ok := byTitle[evil]; !ok {
			t.Errorf("%q is not a safe cell in the csv: %v", evil, keysOfStrings(byTitle))
		}
	}
	if _, ok := byTitle["安全职位"]; !ok {
		t.Error("an ordinary name is left as it is")
	}
	for title, tm := range byTitle {
		if tm != `'-2+3` {
			t.Errorf("the team of %q: %q", title, tm)
		}
	}
	x := xlsxRows(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=jobs&status=all", nil))
	for _, r := range x[1:] {
		if strings.ContainsAny(r[0][:1], "=+-@") || strings.ContainsAny(r[1][:1], "=+-@") {
			t.Errorf("an xlsx cell starts as a formula: %q %q", r[0], r[1])
		}
	}
	// the same for a source that a user typed
	repCand(t, env, candSpec{By: "t-rep-own-a", Source: "=1+1", Created: mustCST(t, "2026-06-10 10:00")})
	src := exportCSV(t, env, testutil.Admin, "type=sources&date_from=2026-06-01&date_to=2026-06-30")
	if len(src) != 2 || src[1][0] != "'=1+1" {
		t.Errorf("a source that starts as a formula is text in the file: %v", src)
	}
}

func keysOfStrings(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// The file follows the requester's scope like the screen: a recruiter's file holds only their own people.
func TestExportFollowsTheScope(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)
	repCand(t, env, candSpec{Name: "OwnedByA", Job: job, By: "t-rep-own-a"})
	repCand(t, env, candSpec{Name: "OwnedByB", Job: job, By: "t-rep-own-b"})
	repCand(t, env, candSpec{Name: "OwnedByNobody", Job: job})

	names := func(who testutil.Identity) string {
		var out []string
		for _, r := range exportCSV(t, env, who, "type=funnel_candidates&stage=intake")[1:] {
			out = append(out, r[0])
		}
		return strings.Join(out, ",")
	}
	if got := names(repOwnA); got != "OwnedByA" {
		t.Errorf("A's file: %q", got)
	}
	if got := names(repOwnB); got != "OwnedByB" {
		t.Errorf("B's file: %q", got)
	}
	if got := names(testutil.Admin); !strings.Contains(got, "OwnedByA") || !strings.Contains(got, "OwnedByB") || !strings.Contains(got, "OwnedByNobody") {
		t.Errorf("the administrator's file: %q", got)
	}
	ovA := exportCSV(t, env, repOwnA, "type=overview")
	for _, r := range ovA[1:] {
		if r[0] == "漏斗" && r[1] == "简历入库" && r[2] != "1" {
			t.Errorf("A's overview file counts %s people at the first level", r[2])
		}
	}
}

func TestExportRejectsWhatItDoesNotKnow(t *testing.T) {
	env := testutil.New(t)
	for _, q := range []string{"", "?type=", "?type=recruitment_funnel", "?type=Overview", "?type=employee_allocation", "?type=../etc/passwd", "?format=csv"} {
		wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+q, nil), 400, "REPORT_TYPE_INVALID")
	}
	for _, f := range []string{"pdf", "XLSX", "json", "csv%3Bx"} {
		wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=overview&format="+f, nil), 400, "REPORT_FORMAT_UNSUPPORTED")
	}
	// the parameters of the tab are checked like on the screen
	wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=overview&date_from=bad", nil), 400, "REPORT_RECRUIT_DATE_INVALID")
	wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=hr_performance&days=0", nil), 400, "REPORT_RECRUIT_NUMBER_OUT_OF_RANGE")
	wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=funnel_candidates", nil), 400, "REQUEST_PARAM_INVALID")
	wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=interviews&group_by=none", nil), 400, "REQUEST_PARAM_INVALID")
	wantErr(t, env.Do(t, testutil.Admin, "GET", exportBase+"?type=monthly&month=2026-13", nil), 400, "REPORT_RECRUIT_MONTH_INVALID")
}

// A download is an export in the audit log, written at once (not queued), with who and what.
func TestExportIsAudited(t *testing.T) {
	env := testutil.New(t)
	reportRoles(t, env)
	want(t, env.Do(t, repAll, "GET", exportBase+"?type=overview&format=csv", nil), 200)
	rows := auditRowsNow(t, env, "route = '/api/reports/recruitment/export'") // no flush: it is a synchronous event
	if len(rows) != 1 {
		t.Fatalf("one export event, written at once: %d", len(rows))
	}
	r := rows[0]
	if r.Category != "export" || r.Action != "export" || r.Outcome != "success" || s(r.UserID) != "t-rep-all" || r.Method != "GET" {
		t.Errorf("event: %+v", r)
	}
	if !strings.Contains(r.Query, "type=overview") {
		t.Errorf("the query says what was exported: %q", r.Query)
	}
}

func TestSafeFileNamesAreAscii(t *testing.T) {
	env := testutil.New(t)
	r := env.Do(t, testutil.Admin, "GET", exportBase+"?type=sources&format=csv", nil)
	want(t, r, 200)
	cd := r.Header.Get("Content-Disposition")
	for _, c := range cd {
		if c > 126 {
			t.Errorf("a file name with a character that is not ASCII: %q", cd)
		}
	}
	if !strings.Contains(cd, fmt.Sprintf("recruit-sources-%s.csv", time.Now().In(time.FixedZone("CST", 8*3600)).Format("20060102"))) {
		t.Errorf("the name carries the Beijing date: %q", cd)
	}
}

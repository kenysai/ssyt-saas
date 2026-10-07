//go:build integration

package apitest

import (
	"bytes"
	"encoding/csv"
	"net/url"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/dgt-saas/backend/internal/testutil"
)

func (f *reportFixture) export(t *testing.T, id testutil.Identity, body map[string]any) *testutil.Resp {
	return f.env.Do(t, id, "POST", "/api/reports/export", body)
}

func (f *reportFixture) download(t *testing.T, filePath string) *testutil.Resp {
	t.Helper()
	return f.get(t, testutil.Admin, "/api"+filePath)
}

func TestReportExportXLSXAndCSV(t *testing.T) {
	f := newReportFixture(t)
	body := map[string]any{"report_type": "project_summary", "format": "xlsx", "filters": map[string]any{}, "include_charts": true}
	r := f.export(t, testutil.Admin, body)
	want(t, r, 200)
	m := r.Map(t)
	hasKeys(t, m, "file_path", "file_name", "file_size", "created_at")
	if !strings.HasPrefix(m["file_path"].(string), "/reports/download?name=") || !strings.HasSuffix(m["file_name"].(string), ".xlsx") {
		t.Fatalf("unexpected export result %v", m)
	}
	dl := f.download(t, m["file_path"].(string))
	want(t, dl, 200)
	if len(dl.Body) == 0 || float64(len(dl.Body)) != m["file_size"].(float64) {
		t.Fatalf("download size %d vs %v", len(dl.Body), m["file_size"])
	}
	xl, err := excelize.OpenReader(bytes.NewReader(dl.Body))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := xl.GetRows("Report")
	if err != nil || len(rows) < 3 || rows[0][1] != "项目名称" {
		t.Fatalf("xlsx rows=%v err=%v", rows, err)
	}

	body = map[string]any{"report_type": "recruitment_funnel", "format": "csv", "filters": map[string]any{}}
	r = f.export(t, f.reports, body)
	want(t, r, 200)
	dl = f.download(t, r.Map(t)["file_path"].(string))
	want(t, dl, 200)
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(dl.Body, []byte("\xef\xbb\xbf")))).ReadAll()
	if err != nil || len(recs) < 3 || recs[0][1] != "职位名称" {
		t.Fatalf("csv recs=%v err=%v", recs, err)
	}

	for _, rt := range []string{"employee_allocation", "department_summary", "monthly_trend"} {
		filters := map[string]any{"month": "2025-06", "metric": "active_employees", "start_month": "2025-05", "end_month": "2025-06"}
		want(t, f.export(t, testutil.Admin, map[string]any{"report_type": rt, "format": "csv", "filters": filters}), 200)
	}
}

func TestReportExportValidationAndPermissions(t *testing.T) {
	f := newReportFixture(t)
	ok := map[string]any{"report_type": "project_summary", "format": "csv"}
	want(t, f.export(t, testutil.Anonymous, ok), 401)
	want(t, f.export(t, testutil.User("t-none"), ok), 403)
	want(t, f.export(t, f.dashboardOnly, ok), 403)
	want(t, f.export(t, testutil.Admin, map[string]any{"report_type": "nope", "format": "csv"}), 400)
	want(t, f.export(t, testutil.Admin, map[string]any{"report_type": "project_summary", "format": "pdf"}), 400)
	want(t, f.export(t, testutil.Admin, map[string]any{"report_type": "monthly_trend", "format": "csv", "filters": map[string]any{"start_month": "bad", "end_month": "2025-06"}}), 400)
}

func TestReportDownloadRejectsTraversal(t *testing.T) {
	f := newReportFixture(t)
	r := f.export(t, testutil.Admin, map[string]any{"report_type": "department_summary", "format": "csv"})
	want(t, r, 200)
	name := r.Map(t)["file_name"].(string)
	want(t, f.get(t, testutil.Anonymous, "/api/reports/download?name="+name), 401)
	want(t, f.get(t, testutil.User("t-none"), "/api/reports/download?name="+name), 403)
	for _, bad := range []string{"", "..", "../etc/passwd", "../../etc/passwd", "/etc/passwd", "sub/" + name, "missing.csv"} {
		want(t, f.get(t, testutil.Admin, "/api/reports/download?name="+url.QueryEscape(bad)), 404)
	}
}

func TestReportFunnelAISummaryStream(t *testing.T) {
	f := newReportFixture(t)
	p := "/api/reports/recruitment-funnel/ai-summary-stream"
	want(t, f.get(t, testutil.Anonymous, p), 401)
	want(t, f.get(t, testutil.User("t-none"), p), 403)
	want(t, f.get(t, testutil.Admin, p+"?department_id=x"), 400)

	r := f.get(t, testutil.Admin, p)
	want(t, r, 200)
	body := string(r.Body)
	if !strings.Contains(body, `data: {"stage":"delta"`) || !strings.Contains(body, `"stage":"done"`) {
		t.Fatalf("stream missing delta/done: %s", body)
	}
	if !strings.HasSuffix(body, "\n\n") {
		t.Fatalf("stream not terminated by blank line: %q", body)
	}
}

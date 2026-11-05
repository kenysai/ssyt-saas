//go:build integration

package apitest

import (
	"strings"
	"testing"
)

// The export is the month as a file: the lines the close wrote, in the order and with the words the screen uses, and
// only the part of them the caller may read.
func TestSettlementExportWritesTheLinesOfTheMonth(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")
	f.close(t, "2026-09")

	r := f.env.Do(t, f.finance, "GET", "/api/settlement/months/2026-09/export?format=csv", nil)
	want(t, r, 200)
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type %q", ct)
	}
	cd := r.Header.Get("Content-Disposition")
	if !strings.Contains(cd, "attachment") || !strings.Contains(cd, "settlement-202609-") || !strings.HasSuffix(cd, `.csv"`) {
		t.Errorf("content disposition %q", cd)
	}
	body := string(r.Body)
	if !strings.HasPrefix(body, "\xEF\xBB\xBF") {
		t.Fatalf("the csv must start with a UTF-8 BOM (Excel)")
	}
	for _, part := range []string{"员工", "跨BU项目", "T-结算A", "T-结算B", "中级", "普通", "30000"} {
		if !strings.Contains(body, part) {
			t.Errorf("the file does not mention %q: %s", part, body)
		}
	}
	if strings.Contains(body, "赵六") {
		t.Errorf("a person of no line is in the file: %s", body)
	}
}

// xlsx is the default: the file a finance person opens, not a text file.
func TestSettlementExportMakesAnXLSXByDefault(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")
	f.close(t, "2026-09")

	r := f.env.Do(t, f.finance, "GET", "/api/settlement/months/2026-09/export", nil)
	want(t, r, 200)
	if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Errorf("content type %q", ct)
	}
	if !strings.HasPrefix(string(r.Body), "PK") {
		t.Errorf("an xlsx is a zip, starts with %q", r.Body[:min(2, len(r.Body))])
	}
	if cd := r.Header.Get("Content-Disposition"); !strings.HasSuffix(cd, `.xlsx"`) {
		t.Errorf("content disposition %q", cd)
	}
}

// The format is xlsx or csv: the answer names the same code the report exports use, so the screen has one wording.
func TestSettlementExportRefusesAnUnknownFormat(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)

	r := f.env.Do(t, f.finance, "GET", "/api/settlement/months/2026-09/export?format=pdf", nil)
	wantCoded(t, r, 400, "REPORT_FORMAT_UNSUPPORTED", nil)
}

// The file is filtered like the screen: a leader of a BU that is neither side gets no line out of it, and one of a
// BU that lends does - it is their own money.
func TestSettlementExportHoldsOnlyWhatTheReaderMaySee(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")
	f.close(t, "2026-09")

	other := f.env.Department(t, "T-结算C", 0)
	stranger := f.person(t, "周九", other, "mid")
	outsider := f.env.CreateUser(t, "u-setl-outsider", stranger, "bu_leader")

	r := f.env.Do(t, outsider, "GET", "/api/settlement/months/2026-09/export?format=csv", nil)
	want(t, r, 200)
	if body := string(r.Body); strings.Contains(body, "张三") || strings.Contains(body, "跨BU项目") {
		t.Errorf("a pair of another BU is in the outsider's file: %s", body)
	}

	// the leader of the lending BU keeps the row: their BU is the side that is owed
	r = f.env.Do(t, f.leader, "GET", "/api/settlement/months/2026-09/export?format=csv", nil)
	want(t, r, 200)
	if body := string(r.Body); !strings.Contains(body, "张三") {
		t.Errorf("the lending BU's leader lost their own line: %s", body)
	}
}

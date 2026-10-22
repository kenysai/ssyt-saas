//go:build integration

package apitest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/testutil"
)

func rangePath(start, end string, creators string) string {
	p := "/api/interviews/range?start=" + url.QueryEscape(start) + "&end=" + url.QueryEscape(end)
	if creators != "" {
		p += "&creator_ids=" + creators
	}
	return p
}

// putInterview inserts an interview row at the time (RFC 3339) of the candidate, for the calendar's tests.
func putInterview(t *testing.T, env *testutil.Env, cid int, at, result string, jobID any) int {
	t.Helper()
	return env.QueryInt(t, `INSERT INTO interviews (candidate_id, appointment_time, interviewer_name, result, job_id, recorded_by_user_id)
		VALUES ($1, $2::timestamptz, '面试官', $3, $4, 't-rec-a') RETURNING id`, cid, at, result, jobID)
}

func calendarIDs(t *testing.T, env *testutil.Env, who testutil.Identity, path string) []int {
	t.Helper()
	r := env.Do(t, who, "GET", path, nil)
	want(t, r, 200)
	var ids []int
	for _, it := range decodeList(t, r) {
		ids = append(ids, int(it["id"].(float64)))
	}
	return ids
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestInterviewCalendarRange(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	jobA, jobB := env.Job(t, "后端", team), env.Job(t, "前端", team)
	cid := candidateIn(t, env, "Cal", "面试中", jobA)
	const start, end = "2026-06-01T00:00:00Z", "2026-06-03T00:00:00Z"
	before := putInterview(t, env, cid, "2026-05-31T23:59:59Z", "待面试", nil)
	atStart := putInterview(t, env, cid, start, "通过", nil)
	inside2 := putInterview(t, env, cid, "2026-06-02T10:00:00Z", "待面试", nil)
	inside1 := putInterview(t, env, cid, "2026-06-01T10:00:00Z", "爽约", nil)
	atEnd := putInterview(t, env, cid, end, "待定", nil)
	after := putInterview(t, env, cid, "2026-06-03T00:00:01Z", "待面试", nil)
	_, _ = before, after

	// both ends are included, the order is by time, the empty answer is [] (not null)
	if got := calendarIDs(t, env, recA, rangePath(start, end, "")); !sameInts(got, []int{atStart, inside1, inside2, atEnd}) {
		t.Fatalf("range: %v", got)
	}
	if r := env.Do(t, recA, "GET", rangePath("2030-01-01T00:00:00Z", "2030-01-02T00:00:00Z", ""), nil); !strings.Contains(string(r.Body), `"data":[]`) {
		t.Errorf("no interviews is an empty list: %s", r.Body)
	}
	// a zone offset names the same instants: 08:00+08:00 is 00:00Z
	if got := calendarIDs(t, env, recA, rangePath("2026-06-01T08:00:00+08:00", "2026-06-03T08:00:00+08:00", "")); !sameInts(got, []int{atStart, inside1, inside2, atEnd}) {
		t.Errorf("range with offsets: %v", got)
	}

	// the item: the candidate's data and the vacancy (the interview's own, else the candidate's current one)
	env.Exec(t, `UPDATE candidates SET job_id = $2, ai_match_score = 77 WHERE id = $1`, cid, jobB)
	env.Exec(t, `UPDATE interviews SET job_id = $2 WHERE id = $1`, atStart, jobA)
	r := env.Do(t, recA, "GET", rangePath(start, end, ""), nil)
	items := decodeList(t, r)
	first, second := items[0], items[1]
	if first["id"] != float64(atStart) || first["job_title"] != "后端" || second["job_title"] != "前端" || first["project_team_name"] != "T" {
		t.Errorf("the vacancy: %v / %v", first, second)
	}
	for k, v := range map[string]any{"candidate_id": float64(cid), "candidate_name": "Cal", "candidate_current_status": "面试中",
		"candidate_ai_score": float64(77), "round_number": float64(1), "interviewer_name": "面试官", "result": "通过"} {
		if first[k] != v {
			t.Errorf("%s = %#v, want %#v", k, first[k], v)
		}
	}
	for _, k := range []string{"candidate_phone", "technical_feedback", "meeting_link", "meeting_platform", "appointment_time"} {
		if _, ok := first[k]; !ok {
			t.Errorf("missing %s", k)
		}
	}
	sameInstant(t, first["appointment_time"], start)

	// a trashed candidate leaves the calendar; one in the talent pool stays (it is an event, not a stock figure)
	pooled := candidateIn(t, env, "Pooled", "面试中", 0)
	inPool := putInterview(t, env, pooled, "2026-06-02T01:00:00Z", "待面试", nil)
	env.Exec(t, `UPDATE candidates SET candidate_scope = 'pool', reserve_reason = 'x', reserved_at = now(), reserved_by_user_id = 't-rec-a' WHERE id = $1`, pooled)
	trashed := candidateIn(t, env, "Trashed", "面试中", 0)
	putInterview(t, env, trashed, "2026-06-02T02:00:00Z", "待面试", nil)
	want(t, env.Do(t, recA, "DELETE", cpath(trashed, ""), nil), 204)
	got := calendarIDs(t, env, recA, rangePath(start, end, ""))
	if !sameInts(got, []int{atStart, inside1, inPool, inside2, atEnd}) {
		t.Errorf("pool candidates stay, trashed ones go: %v", got)
	}
}

func TestInterviewCalendarScope(t *testing.T) {
	env := testutil.New(t)
	a := env.Candidate(t, "OfA", 0, "t-rec-a")
	b := env.Candidate(t, "OfB", 0, "t-rec-b")
	ia := putInterview(t, env, a, "2026-06-01T10:00:00Z", "待面试", nil)
	ib := putInterview(t, env, b, "2026-06-01T11:00:00Z", "待面试", nil)
	const start, end = "2026-06-01T00:00:00Z", "2026-06-02T00:00:00Z"
	cases := []struct {
		name string
		who  testutil.Identity
		path string
		want []int
	}{
		{"own scope sees its own", recA, rangePath(start, end, ""), []int{ia}},
		{"and not the other's", recB, rangePath(start, end, ""), []int{ib}},
		{"a creator filter cannot widen it", recA, rangePath(start, end, "t-rec-b"), nil},
		{"nor the other's own", recB, rangePath(start, end, "t-rec-a,t-rec-b"), []int{ib}},
		{"a department user with no department sees nothing of theirs", recDept, rangePath(start, end, ""), nil},
		{"view-all sees both", recView, rangePath(start, end, ""), []int{ia, ib}},
		{"admin sees both", testutil.Admin, rangePath(start, end, ""), []int{ia, ib}},
		{"view-all filtered to one creator", recView, rangePath(start, end, "t-rec-b"), []int{ib}},
		{"view-all filtered to two", full, rangePath(start, end, "t-rec-a,t-rec-b"), []int{ia, ib}},
		{"a creator nobody is", recView, rangePath(start, end, "nobody"), nil},
	}
	for _, c := range cases {
		if got := calendarIDs(t, env, c.who, c.path); !sameInts(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestInterviewCalendarValidation(t *testing.T) {
	env := testutil.New(t)
	field := func(f string) map[string]any { return map[string]any{"field": f} }
	t0 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	f := func(d time.Time) string { return d.Format(time.RFC3339) }
	bad := func(name, path, fieldName string) coded {
		return coded{name: name, id: recA, method: "GET", path: path, status: 400, code: "RECRUIT_FIELD_INVALID", details: field(fieldName)}
	}
	runCoded(t, env, []coded{
		bad("no start", "/api/interviews/range?end="+url.QueryEscape(f(t0)), "start"),
		bad("no end", "/api/interviews/range?start="+url.QueryEscape(f(t0)), "end"),
		bad("start without a zone", rangePath("2026-06-01T00:00:00", f(t0), ""), "start"),
		bad("start a date", rangePath("2026-06-01", f(t0), ""), "start"),
		bad("end garbage", rangePath(f(t0), "soon", ""), "end"),
		bad("end before start", rangePath(f(t0.Add(time.Hour)), f(t0), ""), "end"),
		bad("more than 45 days", rangePath(f(t0), f(t0.Add(45*24*time.Hour+time.Second)), ""), "end"),
	})
	want(t, env.Do(t, recA, "GET", rangePath(f(t0), f(t0.Add(45*24*time.Hour)), ""), nil), 200) // exactly 45 days
	want(t, env.Do(t, recA, "GET", rangePath(f(t0), f(t0), ""), nil), 200)                      // start == end
}

func TestInterviewParseLinkNeverFetches(t *testing.T) {
	env := testutil.New(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<span id="tm-meeting-start-date">2026年5月25日</span><span id="tm-meeting-start-time">10:00</span>`))
	}))
	defer srv.Close()

	post := func(who testutil.Identity, text string) *testutil.Resp {
		return env.Do(t, who, "POST", "/api/interviews/parse-link", map[string]any{"text": text})
	}
	// the pasted link points at a server that is listening: the parser must read the text and call nobody
	r := post(recA, "会议 "+srv.URL+"/dm/abc 时间 2026-06-18 15:30，请准时")
	want(t, r, 200)
	m := r.Map(t)
	sameInstant(t, m["appointment_time"], "2026-06-18T07:30:00Z")
	if m["meeting_link"] != srv.URL+"/dm/abc" || m["meeting_platform"] != "" || m["raw_time_hint"] != "2026-06-18 15:30" || m["scrape_error"] != "" {
		t.Errorf("parsed: %v", m)
	}
	// a link with no time in the text is explained, not fetched
	r = post(recA, srv.URL+"/dm/abc")
	want(t, r, 200)
	if m := r.Map(t); m["appointment_time"] != nil || m["scrape_error"] == "" || m["meeting_link"] != srv.URL+"/dm/abc" {
		t.Errorf("link only: %v", m)
	}
	// a platform is told by the host, not by what the path says
	m = post(recA, "https://meeting.tencent.com/dm/x 6月2日 10:00").Map(t)
	if m["meeting_platform"] != "腾讯会议" {
		t.Errorf("platform: %v", m)
	}
	m = post(recA, "https://evil.example/?x=zoom.us 6月2日 10:00").Map(t)
	if m["meeting_platform"] != "" {
		t.Errorf("a look-alike is no platform: %v", m)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the server fetched a pasted link %d times", n)
	}

	wantErr(t, post(recA, ""), 400, "RECRUIT_MEETING_TEXT_REQUIRED")
	wantErr(t, post(recA, "  \n "), 400, "RECRUIT_MEETING_TEXT_REQUIRED")
	wantCoded(t, post(recA, strings.Repeat("字", 5001)), 400, "RECRUIT_FIELD_TOO_LONG", map[string]any{"field": "text", "max": float64(5000)})
	want(t, post(recA, strings.Repeat("字", 5000)), 200)
	wantErr(t, env.Do(t, recA, "POST", "/api/interviews/parse-link", "{nope"), 400, "REQUEST_BODY_INVALID")
	if hits.Load() != 0 {
		t.Fatal("still no fetch")
	}
}

func TestInterviewerOptions(t *testing.T) {
	env := testutil.New(t)
	env.Exec(t, `INSERT INTO users (id, name, status) VALUES ('t-i-b', 'Bravo Interviewer', 'active'), ('t-i-a', 'Alpha Interviewer', 'active'),
		('t-i-off', 'Off Interviewer', 'inactive'), ('t-i-sus', 'Suspended Interviewer', 'suspended')`)
	env.Exec(t, `INSERT INTO users (id, name, status, deleted_at) VALUES ('t-i-del', 'Deleted Interviewer', 'active', now())`)
	r := env.Do(t, recA, "GET", "/api/interviews/interviewer-options", nil)
	want(t, r, 200)
	var names []string
	for _, o := range decodeList(t, r) {
		if strings.HasSuffix(o["name"].(string), "Interviewer") {
			names = append(names, o["name"].(string)+"|"+o["id"].(string))
		}
	}
	if !sameStrings(names, []string{"Alpha Interviewer|t-i-a", "Bravo Interviewer|t-i-b"}) {
		t.Errorf("only active, undeleted users, sorted by name: %v", names)
	}
}

//go:build integration

package apitest

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
)

// A candidate's Base城市 is either a dictionary city or the "other" text, never both, and a code must name a live row
// of the dictionary. What is stored is the code; the name it is shown by is read from the dictionary (the same
// function the employee, vacancy and workplace screens use).
func TestCandidateDistrictCodeCreateAndUpdate(t *testing.T) {
	env := testutil.New(t)
	tempDistricts(t, env)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, deleted_at) VALUES ('339005', '测试城五', 2, '330000', NOW())`)

	stored := func(id int) (string, string) {
		t.Helper()
		var code, city *string
		if err := env.Pool.QueryRow(t.Context(), `SELECT district_code, base_city FROM candidates WHERE id = $1`, id).Scan(&code, &city); err != nil {
			t.Fatal(err)
		}
		return str(code), str(city)
	}
	created := func(body map[string]any) map[string]any {
		t.Helper()
		r := env.Do(t, testutil.Admin, "POST", "/api/candidates", body)
		want(t, r, 201)
		return r.Map(t)
	}
	valid := func(phone string) map[string]any {
		return map[string]any{"name": "候选人", "phone": phone, "resume_text": "resume"}
	}

	// a city: the display name is "省 / 市", and the text channel is empty
	c := created(map[string]any{"name": "甲", "phone": "13800001001", "resume_text": "r", "district_code": "330100"})
	if c["district_code"] != "330100" || c["district_name"] != "浙江 / 杭州" || c["base_city"] != "" {
		t.Fatalf("created %v", c)
	}
	if code, city := stored(idOf(c)); code != "330100" || city != "<nil>" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// a province on its own (香港 has no city level): the name is the province, and English names it Hong Kong
	hk := created(map[string]any{"name": "乙", "phone": "13800001002", "resume_text": "r", "district_code": "810000"})
	if hk["district_code"] != "810000" || hk["district_name"] != "香港" || hk["district_name_en"] != "Hong Kong" {
		t.Fatalf("created %v", hk)
	}
	// the "other" channel
	other := created(map[string]any{"name": "丙", "phone": "13800001003", "resume_text": "r", "base_city": "  伦敦 "})
	if other["base_city"] != "伦敦" || other["district_code"] != nil || other["district_name"] != nil || other["district_name_en"] != "" {
		t.Fatalf("created %v", other)
	}
	if code, city := stored(idOf(other)); code != "<nil>" || city != "伦敦" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// neither: the default text, as before
	none := created(map[string]any{"name": "丁", "phone": "13800001004", "resume_text": "r"})
	if none["base_city"] != "未知" || none["district_code"] != nil || none["district_name"] != nil {
		t.Fatalf("created %v", none)
	}

	// both channels at once is refused, and so is a code that names nothing
	before := env.QueryInt(t, `SELECT count(*) FROM candidates`)
	for _, tc := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"a code and a text", map[string]any{"phone": "13800001005", "district_code": "330100", "base_city": "杭州"}, "RECRUIT_CITY_CONFLICT"},
		{"an unknown code", map[string]any{"phone": "13800001006", "district_code": "999999"}, "RECRUIT_DISTRICT_UNKNOWN"},
		{"a code too short", map[string]any{"phone": "13800001007", "district_code": "3301"}, "RECRUIT_DISTRICT_UNKNOWN"},
		{"a code that is not a code", map[string]any{"phone": "13800001008", "district_code": "hangzhou"}, "RECRUIT_DISTRICT_UNKNOWN"},
		{"a deleted entry", map[string]any{"phone": "13800001009", "district_code": "339005"}, "RECRUIT_DISTRICT_UNKNOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := valid(tc.body["phone"].(string))
			for k, v := range tc.body {
				body[k] = v
			}
			wantErr(t, env.Do(t, testutil.Admin, "POST", "/api/candidates", body), 400, tc.code)
		})
	}
	if after := env.QueryInt(t, `SELECT count(*) FROM candidates`); after != before {
		t.Fatalf("a refused create wrote %d candidates", after-before)
	}

	// updating to a code clears the text, and the other way round
	id := idOf(other)
	r := env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"district_code": "330200"})
	want(t, r, 200)
	if m := r.Map(t); m["district_code"] != "330200" || m["district_name"] != "浙江 / 宁波" || m["base_city"] != "" {
		t.Fatalf("update answer %v", m)
	}
	if code, city := stored(id); code != "330200" || city != "<nil>" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// the trail names the Base城市 by display name, so a code and a text read as one field
	evs := events(t, env, id)
	if last := evs[len(evs)-1]; last[0] != "基础信息修改" || !strings.Contains(last[1], "Base 城市: 伦敦 → 浙江 / 宁波") {
		t.Fatalf("info event: %v", last)
	}
	r = env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"base_city": "拉萨"})
	want(t, r, 200)
	if m := r.Map(t); m["base_city"] != "拉萨" || m["district_code"] != nil || m["district_name"] != nil {
		t.Fatalf("update answer %v", m)
	}
	if code, city := stored(id); code != "<nil>" || city != "拉萨" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	// a code going in over a text, then a blank code: both channels clear (the text reads 未知 again)
	env.Exec(t, `UPDATE candidates SET district_code = NULL, base_city = '拉萨' WHERE id = $1`, id)
	want(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"district_code": "330100"}), 200)
	if code, city := stored(id); code != "330100" || city != "<nil>" {
		t.Fatalf("stored district_code=%q base_city=%q", code, city)
	}
	want(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"district_code": ""}), 200)
	if code, city := stored(id); code != "<nil>" || city != "未知" {
		t.Fatalf("a blank code must clear both: district_code=%q base_city=%q", code, city)
	}
	// a refused change leaves everything alone
	pair := func() string {
		t.Helper()
		var s string
		if err := env.Pool.QueryRow(t.Context(), `SELECT COALESCE(district_code, '-') || '|' || COALESCE(base_city, '-') FROM candidates WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	env.Exec(t, `UPDATE candidates SET district_code = NULL, base_city = '拉萨' WHERE id = $1`, id)
	left := pair()
	for name, body := range map[string]map[string]any{
		"both channels":   {"district_code": "330100", "base_city": "杭州"},
		"an unknown code": {"district_code": "999999"},
	} {
		t.Run("update "+name, func(t *testing.T) {
			wantErr(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), body), 400, map[string]string{
				"both channels": "RECRUIT_CITY_CONFLICT", "an unknown code": "RECRUIT_DISTRICT_UNKNOWN"}[name])
			if got := pair(); got != left {
				t.Fatalf("a refused update changed the Base城市 from %q to %q", left, got)
			}
		})
	}
	// a city survives in the answer of a single read too
	want(t, env.Do(t, testutil.Admin, "PUT", cpath(id, ""), map[string]any{"district_code": "330100"}), 200)
	got := env.Do(t, testutil.Admin, "GET", cpath(id, ""), nil)
	want(t, got, 200)
	if m := got.Map(t); m["district_code"] != "330100" || m["district_name"] != "浙江 / 杭州" {
		t.Fatalf("GET = %v", m)
	}
}

// A province code answers for every city under it -- the reason the code is stored -- and a city code for itself.
func TestCandidateListFilterByDistrictCode(t *testing.T) {
	env := testutil.New(t)
	newCandidate(t, env, testutil.Admin, "a-hz", "13800002001", map[string]any{"district_code": "330100"})
	newCandidate(t, env, testutil.Admin, "b-nb", "13800002002", map[string]any{"district_code": "330200"})
	newCandidate(t, env, testutil.Admin, "c-nj", "13800002003", map[string]any{"district_code": "320100"})
	newCandidate(t, env, testutil.Admin, "d-bj", "13800002004", map[string]any{"base_city": "北京"})

	get := func(q string) string {
		t.Helper()
		r := env.Do(t, testutil.Admin, "GET", "/api/candidates?page_size=100&"+q, nil)
		want(t, r, 200)
		got := names(listPage(t, r))
		sort.Strings(got) // the list is newest first; the expected sets are written alphabetically
		return strings.Join(got, ",")
	}
	cases := map[string]string{
		"district_code=330000": "a-hz,b-nb", // the province finds every city under it
		"district_code=330100": "a-hz",      // a city finds itself
		"district_code=320000": "c-nj",
		"district_code=810000": "", // a province nobody sits in
		"district_code=999999": "", // a code that is not in the dictionary
		"district_code=":       "a-hz,b-nb,c-nj,d-bj",
	}
	for q, exp := range cases {
		if got := get(q); got != exp {
			t.Errorf("?%s: got %q, want %q", q, got, exp)
		}
	}
	// the list carries the display name of the code, and the text channel still matches texts only
	for _, it := range listPage(t, env.Do(t, testutil.Admin, "GET", "/api/candidates?district_code=330100", nil)).Items {
		if it["district_name"] != "浙江 / 杭州" {
			t.Errorf("district_name = %v, want 浙江 / 杭州", it["district_name"])
		}
	}
	if got := get("base_city=%E5%8C%97%E4%BA%AC"); got != "d-bj" {
		t.Errorf("the text channel: %q", got)
	}
}

// A vacancy's Base城市 works the same way: a code or a text, never both.
func TestJobDistrictCodeCreateAndUpdate(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	tempDistricts(t, env)
	env.Exec(t, `INSERT INTO districts (code, name, level, parent_code, deleted_at) VALUES ('339006', '测试城六', 2, '330000', NOW())`)

	stored := func(id int) (string, string) {
		t.Helper()
		var code, loc *string
		if err := env.Pool.QueryRow(t.Context(), `SELECT district_code, base_location FROM job_vacancies WHERE id = $1`, id).Scan(&code, &loc); err != nil {
			t.Fatal(err)
		}
		return str(code), str(loc)
	}

	r := env.Do(t, full, "POST", "/api/jobs", map[string]any{"title": "杭州岗", "project_team_id": team, "district_code": "330100"})
	want(t, r, 201)
	j := r.Map(t)
	id := idOf(j)
	if j["district_code"] != "330100" || j["district_name"] != "浙江 / 杭州" || j["base_location"] != "" {
		t.Fatalf("created %v", j)
	}
	if code, loc := stored(id); code != "330100" || loc != "<nil>" {
		t.Fatalf("stored district_code=%q base_location=%q", code, loc)
	}
	// a text vacancy keeps its text (and carries no English name: the dictionary is not in it)
	r = env.Do(t, full, "POST", "/api/jobs", map[string]any{"title": "海外岗", "project_team_id": team, "base_location": "新加坡"})
	want(t, r, 201)
	txt := r.Map(t)
	if txt["base_location"] != "新加坡" || txt["district_code"] != nil || txt["district_name"] != nil || txt["district_name_en"] != "" {
		t.Fatalf("created %v", txt)
	}

	for name, body := range map[string]struct {
		body map[string]any
		code string
	}{
		"a code and a text": {map[string]any{"title": "x", "project_team_id": team, "district_code": "330100", "base_location": "杭州"}, "RECRUIT_CITY_CONFLICT"},
		"an unknown code":   {map[string]any{"title": "x", "project_team_id": team, "district_code": "999999"}, "RECRUIT_DISTRICT_UNKNOWN"},
		"a deleted entry":   {map[string]any{"title": "x", "project_team_id": team, "district_code": "339006"}, "RECRUIT_DISTRICT_UNKNOWN"},
	} {
		t.Run(name, func(t *testing.T) {
			wantErr(t, env.Do(t, full, "POST", "/api/jobs", body.body), 400, body.code)
		})
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM job_vacancies`); n != 2 {
		t.Fatalf("refused creates wrote vacancies (%d)", n)
	}

	// updating to a code clears the text, and a blank code clears both
	r = env.Do(t, full, "PUT", "/api/jobs/"+itoa(idOf(txt)), map[string]any{"district_code": "330200"})
	want(t, r, 200)
	if m := r.Map(t); m["district_code"] != "330200" || m["district_name"] != "浙江 / 宁波" || m["base_location"] != "" {
		t.Fatalf("update answer %v", m)
	}
	if code, loc := stored(idOf(txt)); code != "330200" || loc != "<nil>" {
		t.Fatalf("stored district_code=%q base_location=%q", code, loc)
	}
	wantErr(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(idOf(txt)), map[string]any{"district_code": "330100", "base_location": "杭州"}), 400, "RECRUIT_CITY_CONFLICT")
	// the refused update wrote nothing
	if code, loc := stored(idOf(txt)); code != "330200" || loc != "<nil>" {
		t.Fatalf("a refused update changed the vacancy: district_code=%q base_location=%q", code, loc)
	}
	// a text going in over a code clears the code
	want(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(idOf(txt)), map[string]any{"base_location": "无锡"}), 200)
	if code, loc := stored(idOf(txt)); code != "<nil>" || loc != "无锡" {
		t.Fatalf("stored district_code=%q base_location=%q", code, loc)
	}
	// a blank code clears both
	want(t, env.Do(t, full, "PUT", "/api/jobs/"+itoa(idOf(txt)), map[string]any{"district_code": ""}), 200)
	if code, loc := stored(idOf(txt)); code != "<nil>" || loc != "<nil>" {
		t.Fatalf("a blank code must clear both: district_code=%q base_location=%q", code, loc)
	}
}

// A province code answers for every city under it, on the vacancy list too.
func TestJobListFilterByDistrictCode(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	mk := func(title string, body map[string]any) {
		t.Helper()
		b := map[string]any{"title": title, "project_team_id": team}
		for k, v := range body {
			b[k] = v
		}
		want(t, env.Do(t, full, "POST", "/api/jobs", b), 201)
	}
	mk("hz", map[string]any{"district_code": "330100"})
	mk("nb", map[string]any{"district_code": "330200"})
	mk("nj", map[string]any{"district_code": "320100"})
	mk("bj", map[string]any{"base_location": "北京"})

	get := func(q string) string {
		t.Helper()
		var jobs []map[string]any
		r := env.Do(t, recView, "GET", "/api/jobs"+q, nil)
		want(t, r, 200)
		r.Decode(t, &jobs)
		out := []string{}
		for _, j := range jobs {
			out = append(out, j["title"].(string))
		}
		sort.Strings(out) // the list is newest first; the expected sets are written alphabetically
		return strings.Join(out, ",")
	}
	for q, exp := range map[string]string{
		"district_code=330000": "hz,nb",
		"district_code=330100": "hz",
		"district_code=320000": "nj",
		"district_code=810000": "",
		"base_location=%E5%8C%97%E4%BA%AC": "bj",
	} {
		if got := get("?" + q); got != exp {
			t.Errorf("?%s: got %q, want %q", q, got, exp)
		}
	}
}

// A candidate an import writes with a city the dictionary knows stores the code and leaves the text empty; one whose
// text names no district (an overseas city) keeps its text. A city the dictionary does not carry never fails the row,
// and what the uploader sees is still the text the resume read.
func TestCandidateImportMatchesDistrict(t *testing.T) {
	env := testutil.New(t)
	team := env.ProjectTeam(t, "T")
	job := env.Job(t, "J", team)

	replyWithCity := func(raw, city string) string {
		var m map[string]any
		if err := json.Unmarshal([]byte(fakeai.CleanContent(raw)), &m); err != nil {
			t.Fatal(err)
		}
		m["basics"].(map[string]any)["base_city"] = city
		b, _ := json.Marshal(m)
		return string(b)
	}
	importFrom := func(filename, city, phone string) int {
		t.Helper()
		resume := txtResume("候选人", phone)
		env.FakeAI.Script(func(r fakeai.Request) *fakeai.Reply {
			if r.Kind == fakeai.KindClean {
				return &fakeai.Reply{Content: replyWithCity(string(resume), city)}
			}
			return nil
		})
		_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, filename, resume)
		return savedID(t, evs)
	}

	matched := importFrom("hz.txt", "杭州", "138-0000-2001")
	if cstr(t, env, matched, "district_code") != "330100" || cstr(t, env, matched, "base_city") != "" {
		t.Fatalf("a resume that reads 杭州: district_code=%q base_city=%q",
			cstr(t, env, matched, "district_code"), cstr(t, env, matched, "base_city"))
	}
	// a name that is both a province and a city lands on the city
	jl := importFrom("jl.txt", "吉林", "138-0000-2002")
	if cstr(t, env, jl, "district_code") != "220200" {
		t.Fatalf("吉林: district_code=%q, want 220200", cstr(t, env, jl, "district_code"))
	}
	unmatched := importFrom("ldn.txt", "伦敦", "138-0000-2003")
	if cstr(t, env, unmatched, "district_code") != "" || cstr(t, env, unmatched, "base_city") != "伦敦" {
		t.Fatalf("a resume that reads 伦敦: district_code=%q base_city=%q",
			cstr(t, env, unmatched, "district_code"), cstr(t, env, unmatched, "base_city"))
	}
	// the fallback (no city read at all) is the default text, and it names no district
	unknown := importFrom("unknown.txt", "", "138-0000-2004")
	if cstr(t, env, unknown, "district_code") != "" || cstr(t, env, unknown, "base_city") != "未知" {
		t.Fatalf("a resume that reads no city: district_code=%q base_city=%q",
			cstr(t, env, unknown, "district_code"), cstr(t, env, unknown, "base_city"))
	}
}

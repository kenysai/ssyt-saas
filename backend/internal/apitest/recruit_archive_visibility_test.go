//go:build integration

package apitest

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

const sensitive = "面试评价：不要再约，态度很差"

// archiveBatchWith writes a batch of one person with the columns 岗位 (public) and 面试评价 (sensitive) and returns
// the batch id. public lists the columns the batch opens to every recruiter.
func archiveBatchWith(t *testing.T, env *testutil.Env, id, phone, name string, public ...string) string {
	t.Helper()
	if public == nil {
		public = []string{}
	}
	env.Exec(t, `INSERT INTO resume_archive_batches (id, filename, headers, public_fields, row_count)
		VALUES ($1::varchar, $1::varchar || '.xlsx', ARRAY['日期','岗位','面试评价'], $2::text[], 1)`, id, public)
	env.Exec(t, `INSERT INTO resume_archive (phone_norm, phone_raw, name, source_sheet, data, import_batch)
		VALUES ($1, $1, $2, '2023面试', jsonb_build_object('日期', '2023-05-01', '岗位', 'Java', '面试评价', $3::text), $4)`, phone, name, sensitive, id)
	return id
}

func hitRecords(t *testing.T, evs []sseEvent) []map[string]any {
	t.Helper()
	last := lastEvent(evs)
	var raw any
	switch last.stage() {
	case "archive_hit":
		raw = last["records"]
	case "dedup_error":
		raw = last["archive_records"]
	default:
		t.Fatalf("the stream did not end in a hit: %v", stagesOf(evs))
	}
	var out []map[string]any
	for _, r := range raw.([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

// The core of the visibility model: a recruiter told of a history gets only the columns of the batch that were
// opened, with the number of the hidden ones; the sensitive column is not in the stream, in the timeline or
// anywhere else a recruiter can read.
func TestArchiveHitShowsOnlyThePublicColumns(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	archiveBatchWith(t, env, "b1", "13800001111", "历史张三", "岗位")
	file := txtResume("张三", "138-0000-1111")

	// 1. the upload stream's pre-check
	r, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", file)
	if strings.Contains(string(r.Body), "不要再约") || strings.Contains(string(r.Body), "面试评价") {
		t.Fatalf("the sensitive column is in the stream: %s", r.Body)
	}
	recs := hitRecords(t, evs)
	if len(recs) != 1 {
		t.Fatalf("records: %v", recs)
	}
	data := recs[0]["data"].(map[string]any)
	if len(data) != 1 || data["岗位"] != "Java" || recs[0]["hidden_field_count"].(float64) != 2 || recs[0]["name"] != "历史张三" {
		t.Errorf("record: %v", recs[0])
	}

	// 2. the duplicate answer, which carries the records along
	holder := candidateWithPhone(t, env, "已有的张三", "13800001111", "t-rec-a")
	_ = holder
	r, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job), "force_archive": "true"}, "b.txt", file)
	if strings.Contains(string(r.Body), "不要再约") {
		t.Fatalf("the sensitive column is in the duplicate answer: %s", r.Body)
	}
	if recs := hitRecords(t, evs); len(recs) != 1 || recs[0]["hidden_field_count"].(float64) != 2 {
		t.Errorf("dedup records: %v", recs)
	}
	env.Exec(t, `UPDATE candidates SET deleted_at = now() WHERE id = $1`, holder)

	// 3. the batch import still counts the hits (a count and a note, no content)
	_, task := batchStart(t, env, recA, map[string]string{"job_id": itoa(job)}, resumeFile("c.txt", "张三", "138-0000-1111"))
	env.DrainRecruit(t)
	v := batchStatus(t, env, recA, task)
	if v.SuccessCount != 1 || v.TopCandidates[0].ArchiveHitCount != 1 {
		t.Fatalf("the batch must still count the hit: %+v", v)
	}
	if l := v.logWith("file.archive_hit"); l == nil || l.Params["count"].(float64) != 1 {
		t.Errorf("log: %v", v.keys())
	}
	body := env.Do(t, recA, "GET", cpath(v.TopCandidates[0].CandidateID, "/timeline"), nil).Body
	if strings.Contains(string(body), "不要再约") {
		t.Fatal("the timeline carries the sensitive column")
	}

	// the batch opens more: the next hit shows it at once; closing it all hides everything
	want(t, env.Do(t, full, "PUT", archivePath+"/batches/b1", map[string]any{"public_fields": []string{"岗位", "日期"}}), 200)
	env.Exec(t, `UPDATE candidates SET deleted_at = now()`)
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "d.txt", file)
	recs = hitRecords(t, evs)
	if d := recs[0]["data"].(map[string]any); len(d) != 2 || d["日期"] != "2023-05-01" || recs[0]["hidden_field_count"].(float64) != 1 {
		t.Errorf("after opening the date: %v", recs[0])
	}
	want(t, env.Do(t, full, "PUT", archivePath+"/batches/b1", map[string]any{"public_fields": []string{}}), 200)
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "e.txt", file)
	recs = hitRecords(t, evs)
	if d := recs[0]["data"].(map[string]any); len(d) != 0 || recs[0]["hidden_field_count"].(float64) != 3 {
		t.Errorf("after closing everything, the hit is still found but empty: %v", recs[0])
	}
}

// A batch that opens nothing is the default: the number of hits is right, the content empty. Two batches with
// different public columns are cut each by its own.
func TestArchiveHitsOfSeveralBatches(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	archiveBatchWith(t, env, "closed", "13800002222", "甲")
	archiveBatchWith(t, env, "open", "13800002222", "乙", "日期", "岗位", "面试评价")
	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("李四", "138-0000-2222"))
	recs := hitRecords(t, evs)
	if len(recs) != 2 {
		t.Fatalf("records: %v", recs)
	}
	for _, rec := range recs {
		d := rec["data"].(map[string]any)
		switch rec["name"] {
		case "甲":
			if len(d) != 0 || rec["hidden_field_count"].(float64) != 3 {
				t.Errorf("the closed batch: %v", rec)
			}
		case "乙":
			if len(d) != 3 || rec["hidden_field_count"].(float64) != 0 {
				t.Errorf("the open batch: %v", rec)
			}
		default:
			t.Errorf("record %v", rec)
		}
	}
}

// Reading the whole library needs recruit:archive-view: a recruiter (edit), a viewer (view), a user with
// recruit:archive but no archive-view, and nobody get in; the browse list and the statistics show the complete data.
func TestArchiveBrowseNeedsTheViewPermission(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_arch_read2", "all", "recruit:view", "recruit:archive-view")
	roleWithScope(t, env, "t_arch_manage2", "all", "recruit:view", "recruit:archive")
	reader := env.CreateUser(t, "u-arch-read2", 0, "t_arch_read2")
	manager := env.CreateUser(t, "u-arch-manage2", 0, "t_arch_manage2")
	archiveBatchWith(t, env, "b1", "13800001111", "历史张三", "岗位")

	for _, path := range []string{archivePath, archivePath + "/stats"} {
		wantErr(t, env.Do(t, testutil.Anonymous, "GET", path, nil), 401, "UNAUTHORIZED")
		for name, who := range map[string]testutil.Identity{"recruiter": recA, "view only": recView, "no permission": noPerm, "archive only": manager} {
			if r := env.Do(t, who, "GET", path, nil); r.Status != 403 || strings.Contains(string(r.Body), "不要再约") {
				t.Errorf("GET %s as %s: %s", path, name, r)
			}
		}
		for name, who := range map[string]testutil.Identity{"archive-view": reader, "full": full, "admin": testutil.Admin} {
			if r := env.Do(t, who, "GET", path, nil); r.Status != 200 {
				t.Errorf("GET %s as %s: %s", path, name, r)
			}
		}
	}
	r := env.Do(t, reader, "GET", archivePath, nil)
	p := listPage(t, r)
	if p.Total != 1 || p.Items[0]["data"].(map[string]any)["面试评价"] != sensitive || p.Items[0]["batch_id"] != "b1" || p.Items[0]["phone_raw"] != "13800001111" {
		t.Errorf("the browse list shows the whole record: %v", p.Items)
	}
}

// Browsing: search by name (contains, no case) or by mobile number (exact, written any way), by batch and by sheet,
// newest first, paged, the page size capped.
func TestArchiveBrowseSearchAndPaging(t *testing.T) {
	env := testutil.New(t)
	archiveBatchWith(t, env, "b1", "13800001111", "张三丰")
	archiveBatchWith(t, env, "b2", "13800002222", "张无忌")
	archiveBatchWith(t, env, "b3", "13800003333", "Alice Zhang")
	env.Exec(t, `UPDATE resume_archive SET source_sheet = '供应商' WHERE import_batch = 'b2'`)
	get := func(q string) page {
		t.Helper()
		return listPage(t, env.Do(t, full, "GET", archivePath+q, nil))
	}
	if got := names(get("")); !sameStrings(got, []string{"Alice Zhang", "张无忌", "张三丰"}) {
		t.Errorf("newest first: %v", got)
	}
	if got := names(get("?q=" + url.QueryEscape("张"))); !sameStrings(got, []string{"张无忌", "张三丰"}) {
		t.Errorf("name contains: %v", got)
	}
	if got := names(get("?q=ALICE")); !sameStrings(got, []string{"Alice Zhang"}) {
		t.Errorf("name ignores case: %v", got)
	}
	if got := names(get("?q=" + url.QueryEscape("138-0000-2222"))); !sameStrings(got, []string{"张无忌"}) {
		t.Errorf("a number written with dashes: %v", got)
	}
	if got := names(get("?q=" + url.QueryEscape("+86 13800001111"))); !sameStrings(got, []string{"张三丰"}) {
		t.Errorf("a number with a country code: %v", got)
	}
	if got := get("?q=13800009999"); got.Total != 0 || len(got.Items) != 0 {
		t.Errorf("no match: %+v", got)
	}
	// LIKE wildcards are plain characters
	if got := get("?q=" + url.QueryEscape("%")); got.Total != 0 {
		t.Errorf("a percent sign is not a wildcard: %v", names(got))
	}
	if got := names(get("?batch_id=b3")); !sameStrings(got, []string{"Alice Zhang"}) {
		t.Errorf("by batch: %v", got)
	}
	if got := names(get("?source_sheet=" + url.QueryEscape("供应商"))); !sameStrings(got, []string{"张无忌"}) {
		t.Errorf("by sheet: %v", got)
	}
	if p := get("?page_size=1&page=2"); p.Total != 3 || p.Page != 2 || p.PageSize != 1 || !sameStrings(names(p), []string{"张无忌"}) {
		t.Errorf("paging: %+v", p)
	}
	if p := get("?page_size=500"); p.PageSize != 200 {
		t.Errorf("the page size is capped at 200: %d", p.PageSize)
	}
	if p := get(""); p.PageSize != 50 {
		t.Errorf("the default page size is 50: %d", p.PageSize)
	}
	wantErr(t, env.Do(t, full, "GET", archivePath+"?page=0", nil), 400, "RECRUIT_FIELD_INVALID")
	wantErr(t, env.Do(t, full, "GET", archivePath+"?page=x", nil), 400, "REQUEST_PARAM_INVALID")
}

func TestArchiveStats(t *testing.T) {
	env := testutil.New(t)
	archiveBatchWith(t, env, "b1", "13800001111", "甲")
	archiveBatchWith(t, env, "b2", "13800002222", "乙")
	env.Exec(t, `UPDATE resume_archive SET source_sheet = '供应商' WHERE import_batch = 'b2'`)
	env.Exec(t, `UPDATE resume_archive_batches SET imported_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = 'b2'`)
	env.Exec(t, `UPDATE resume_archive_batches SET imported_by_user_id = 't-full' WHERE id = 'b1'`)
	r := env.Do(t, full, "GET", archivePath+"/stats", nil)
	want(t, r, 200)
	var st struct {
		Total   int `json:"total"`
		BySheet []struct {
			SourceSheet string `json:"source_sheet"`
			Count       int    `json:"count"`
		} `json:"by_sheet"`
		Batches []struct {
			ID           string   `json:"batch_id"`
			RowCount     int      `json:"row_count"`
			Expired      bool     `json:"expired"`
			PublicFields []string `json:"public_fields"`
			Headers      []string `json:"headers"`
			ImportedBy   *string  `json:"imported_by_name"`
		} `json:"batches"`
	}
	r.Decode(t, &st)
	if st.Total != 1 || len(st.BySheet) != 1 || st.BySheet[0].SourceSheet != "2023面试" {
		t.Errorf("the expired batch is not counted: %+v", st)
	}
	if len(st.Batches) != 2 || st.Batches[0].ID != "b1" || st.Batches[0].Expired || st.Batches[1].ID != "b2" || !st.Batches[1].Expired ||
		len(st.Batches[0].Headers) != 3 || st.Batches[0].PublicFields == nil || st.Batches[0].ImportedBy == nil || *st.Batches[0].ImportedBy != "Test Full" {
		t.Errorf("the batches (the expired one is listed, so that it can be cleared): %+v", st.Batches)
	}
}

// What PUT /batches/:id accepts: columns of the file's own headers, de-duplicated; null or [] closes all; a column
// that is not a header is refused (names the field) and changes nothing; an unknown batch is a 404.
func TestArchiveBatchPublicFields(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_arch_read3", "all", "recruit:view", "recruit:archive-view")
	reader := env.CreateUser(t, "u-arch-read3", 0, "t_arch_read3")
	archiveBatchWith(t, env, "b1", "13800001111", "甲", "岗位")
	put := func(who testutil.Identity, id string, body any) *testutil.Resp {
		return env.Do(t, who, "PUT", archivePath+"/batches/"+id, body)
	}
	public := func() string { return cstrBatch(t, env, "b1", "public_fields") }

	r := put(full, "b1", map[string]any{"public_fields": []string{"日期", "岗位", "日期"}})
	want(t, r, 200)
	if got := r.Map(t)["public_fields"].([]any); len(got) != 2 || public() != "{日期,岗位}" {
		t.Errorf("stored %s answer %v", public(), got)
	}
	r = put(full, "b1", map[string]any{"public_fields": []string{"岗位", "手机号"}})
	wantErr(t, r, 400, "RECRUIT_ARCHIVE_FIELD_UNKNOWN")
	if errDetails(t, r)["field"] != "手机号" || public() != "{日期,岗位}" {
		t.Errorf("a refused edit changed the batch: %s %v", public(), errDetails(t, r))
	}
	wantErr(t, put(full, "b1", map[string]any{"public_fields": []string{"  "}}), 400, "RECRUIT_ARCHIVE_FIELD_UNKNOWN")
	// the other fields stay when only the retention is sent
	want(t, put(full, "b1", map[string]any{"retention_days": 30}), 200)
	if public() != "{日期,岗位}" || cstrBatch(t, env, "b1", "expires_at") == "" {
		t.Errorf("retention only: public %s", public())
	}
	want(t, put(full, "b1", map[string]any{"public_fields": nil}), 200)
	if public() != "{}" {
		t.Errorf("null closes everything: %s", public())
	}
	wantErr(t, put(full, "nope", map[string]any{"public_fields": []string{}}), 404, "RECRUIT_ARCHIVE_BATCH_NOT_FOUND")
	wantErr(t, put(full, "b1", "{bad"), 400, "REQUEST_BODY_INVALID")
	wantErr(t, put(full, "b1", map[string]any{"public_fields": "岗位"}), 400, "REQUEST_FIELD_INVALID")
	// permissions: choosing what recruiters see is for recruit:archive
	wantErr(t, put(testutil.Anonymous, "b1", map[string]any{"public_fields": []string{"岗位"}}), 401, "UNAUTHORIZED")
	for name, who := range map[string]testutil.Identity{"recruiter": recA, "view only": recView, "no permission": noPerm, "archive-view only": reader} {
		if r := put(who, "b1", map[string]any{"public_fields": []string{"岗位"}}); r.Status != 403 {
			t.Errorf("%s: %s", name, r)
		}
	}
	if public() != "{}" {
		t.Errorf("a refused request changed the batch: %s", public())
	}
}

// The sheet an old record came from is free text of the old system (a sheet may be called "黑名单"): a hint shows it
// only when the batch opens the pseudo column 来源表, and the hits are ordered by the batch's import time and never by
// a hidden date column.
func TestArchiveHitSheetNeedsThePublicPseudoColumnAndOrderIgnoresHiddenDates(t *testing.T) {
	env := testutil.New(t)
	job := intakeJob(t, env, "后端工程师")
	// b-old was imported first but its (hidden) date is the newest; b-new was imported later with an old hidden date
	env.Exec(t, `INSERT INTO resume_archive_batches (id, filename, headers, public_fields, row_count, imported_at)
		VALUES ('b-old', 'old.xlsx', ARRAY['日期','岗位'], ARRAY['岗位'], 1, '2023-01-01'),
		       ('b-new', 'new.xlsx', ARRAY['日期','岗位'], ARRAY['岗位','来源表'], 1, '2024-01-01')`)
	env.Exec(t, `INSERT INTO resume_archive (phone_norm, phone_raw, name, source_sheet, data, import_batch) VALUES
		('13800001111', '13800001111', '乙', '2023面试', '{"日期":"2000-01-01","岗位":"Go"}', 'b-new'),
		('13800001111', '13800001111', '甲', '黑名单', '{"日期":"2099-01-01","岗位":"Java"}', 'b-old')`)

	_, evs := intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "a.txt", txtResume("张三", "138-0000-1111"))
	recs := hitRecords(t, evs)
	if len(recs) != 2 || recs[0]["name"] != "乙" || recs[1]["name"] != "甲" {
		t.Fatalf("the order follows the import time of the batch, not a hidden date: %v", recs)
	}
	if recs[0]["source_sheet"] != "2023面试" {
		t.Errorf("a batch that opens 来源表 shows the sheet: %v", recs[0])
	}
	if recs[1]["source_sheet"] != nil {
		t.Errorf("a batch that does not open 来源表 must not show the sheet: %v", recs[1])
	}
	if strings.Contains(fmt.Sprint(recs[1]), "黑名单") {
		t.Errorf("the sheet name leaked: %v", recs[1])
	}

	// the pseudo column is a valid public column although no file has such a header
	r := env.Do(t, full, "PUT", archivePath+"/batches/b-old", map[string]any{"public_fields": []string{"来源表"}})
	want(t, r, 200)
	_, evs = intakeUpload(t, env, recA, map[string]string{"job_id": itoa(job)}, "b.txt", txtResume("张三", "138-0000-1111"))
	if recs := hitRecords(t, evs); recs[1]["source_sheet"] != "黑名单" {
		t.Errorf("once opened, the sheet shows: %v", recs[1])
	}
}

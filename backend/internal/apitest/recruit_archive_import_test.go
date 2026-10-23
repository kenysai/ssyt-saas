//go:build integration

package apitest

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const archivePath = "/api/resume-archive"

// archiveXLSX builds a workbook with the sheets in order; each sheet is its rows (from A1).
func archiveXLSX(t *testing.T, sheets ...archiveSheet) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, s := range sheets {
		if i == 0 {
			_ = f.SetSheetName("Sheet1", s.name)
		} else if _, err := f.NewSheet(s.name); err != nil {
			t.Fatal(err)
		}
		for r, row := range s.rows {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
				if err := f.SetCellValue(s.name, cell, v); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type archiveSheet struct {
	name string
	rows [][]any
}

// the standard file: a title row above the header, two sheets with different columns, one row without a number
func standardArchiveFile(t *testing.T) []byte {
	return archiveXLSX(t,
		archiveSheet{"内部简历", [][]any{
			{"2023 年面试记录"},
			{"日期", "姓名", "电话", "岗位", "面试评价", "备注"},
			{"2023-02-01", "张三", "13800001111", "Java", "一般", "不要再约"},
			{"2023-03-01", "李四", "138 0000 2222", "Go", "不错", ""},
			{"2023-04-01", "无号码", "待补", "Go", "", ""},
		}},
		archiveSheet{"供应商", [][]any{
			{"姓名", "手机号", "公司", "岗位"},
			{"王五", 13900003333, "某某外包", "测试"},
		}},
		archiveSheet{"说明", [][]any{{"这一页没有表头"}}},
	)
}

func importArchive(t *testing.T, env *testutil.Env, who testutil.Identity, name string, data []byte, fields map[string]string) *testutil.Resp {
	t.Helper()
	return env.DoMultipart(t, who, "POST", archivePath+"/import", fields, testutil.FormFile{Field: "file", Name: name, Data: data})
}

func archiveRows(t *testing.T, env *testutil.Env) int {
	return env.QueryInt(t, `SELECT count(*) FROM resume_archive`)
}

func archiveBatches(t *testing.T, env *testutil.Env) int {
	return env.QueryInt(t, `SELECT count(*) FROM resume_archive_batches`)
}

// An .xlsx with several sheets: the header is found below a title row, each sheet on its own, a row with no usable
// number is counted, the answer says what became of every sheet, and the batch row and every record are in the
// database with the hash of the file and nothing public.
func TestArchiveImportXLSX(t *testing.T) {
	env := testutil.New(t)
	file := standardArchiveFile(t)
	r := importArchive(t, env, full, "历史记录.xlsx", file, nil)
	want(t, r, 201)
	d := r.Map(t)
	if d["imported"].(float64) != 3 || d["skipped_no_phone"].(float64) != 1 || d["truncated_cells"].(float64) != 0 || d["filename"] != "历史记录.xlsx" {
		t.Fatalf("answer: %v", d)
	}
	sheets := d["sheets"].([]any)
	if len(sheets) != 3 {
		t.Fatalf("sheets: %v", sheets)
	}
	if s := sheets[0].(map[string]any); s["sheet"] != "内部简历" || s["imported"].(float64) != 2 || s["skipped_no_phone"].(float64) != 1 || s["note"] != nil {
		t.Errorf("sheet 1: %v", s)
	}
	if s := sheets[2].(map[string]any); s["sheet"] != "说明" || s["note"] != "no_header" || s["imported"].(float64) != 0 {
		t.Errorf("a sheet with no header is noted with a code, not a sentence: %v", s)
	}
	headers := fmt.Sprint(d["headers"])
	if headers != "[日期 姓名 电话 岗位 面试评价 备注 手机号 公司]" {
		t.Errorf("headers (the union over the sheets): %s", headers)
	}
	if d["expires_at"] == nil {
		t.Error("the default retention is three years, not for good")
	}
	id := d["batch_id"].(string)
	if len(id) != 32 || strings.Trim(id, "abcdefghijklmnopqrstuvwxyz") != "" {
		t.Errorf("batch id %q: 32 letters (the audit trail would mask a long digit run in an identifier)", id)
	}

	if archiveRows(t, env) != 3 || archiveBatches(t, env) != 1 {
		t.Fatalf("rows %d batches %d", archiveRows(t, env), archiveBatches(t, env))
	}
	var rows, skipped int
	var kind, by, sha string
	var public, hdrs []string
	var ttl float64
	if err := env.Pool.QueryRow(t.Context(), `SELECT row_count, skipped_no_phone, source_kind, imported_by_user_id, file_sha256, public_fields, headers,
			extract(epoch FROM expires_at - imported_at) / 86400 FROM resume_archive_batches WHERE id = $1`, id).
		Scan(&rows, &skipped, &kind, &by, &sha, &public, &hdrs, &ttl); err != nil {
		t.Fatal(err)
	}
	if rows != 3 || skipped != 1 || kind != "xlsx" || by != "t-full" || len(sha) != 64 || len(public) != 0 || len(hdrs) != 8 || ttl < 1094.9 || ttl > 1095.1 {
		t.Errorf("batch row: rows=%d skipped=%d kind=%s by=%s sha=%q public=%v headers=%v ttl=%v days", rows, skipped, kind, by, sha, public, hdrs, ttl)
	}
	// a record as stored: normalised number, the raw one kept, the sheet, the values as text, empty cells left out
	var norm, raw, sheet, eval string
	var hasNote bool
	if err := env.Pool.QueryRow(t.Context(), `SELECT phone_norm, phone_raw, source_sheet, data->>'面试评价', data ? '备注' FROM resume_archive WHERE name = '李四'`).
		Scan(&norm, &raw, &sheet, &eval, &hasNote); err != nil {
		t.Fatal(err)
	}
	if norm != "13800002222" || raw != "138 0000 2222" || sheet != "内部简历" || eval != "不错" || hasNote {
		t.Errorf("record: %q %q %q %q note=%v", norm, raw, sheet, eval, hasNote)
	}
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_archive WHERE phone_norm = '13900003333' AND data->>'手机号' = '13900003333'`); n != 1 {
		t.Error("a number cell became text without an exponent or a decimal point")
	}
}

// A .csv: UTF-8 with a byte order mark, and GB18030 (what a Chinese Excel writes); another encoding is refused.
func TestArchiveImportCSV(t *testing.T) {
	env := testutil.New(t)
	text := "姓名,电话,岗位\n张三,13800001111,Java\n李四,13800002222,Go\n"
	want(t, importArchive(t, env, full, "a.csv", append([]byte{0xEF, 0xBB, 0xBF}, text...), nil), 201)
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(strings.ReplaceAll(text, "Java", "测试工程师")))
	if err != nil {
		t.Fatal(err)
	}
	r := importArchive(t, env, full, "b.CSV", gb, nil)
	want(t, r, 201)
	if n := env.QueryInt(t, `SELECT count(*) FROM resume_archive WHERE data->>'岗位' = '测试工程师' AND name = '张三' AND source_sheet = 'CSV'`); n != 1 {
		t.Error("the GB18030 file was not read as Chinese")
	}
	if kind := cstrBatch(t, env, r.Map(t)["batch_id"].(string), "source_kind"); kind != "csv" {
		t.Errorf("kind %s", kind)
	}
	before := archiveRows(t, env)
	wantErr(t, importArchive(t, env, full, "c.csv", []byte{0xFF, 0xFE, 'x', 0, 'y', 0}, nil), 400, "RECRUIT_ARCHIVE_ENCODING")
	wantErr(t, importArchive(t, env, full, "d.csv", append([]byte("姓名,电话\n张三,13800009999\n"), 0x81), nil), 400, "RECRUIT_ARCHIVE_ENCODING")
	if archiveRows(t, env) != before {
		t.Fatal("a refused file stored rows")
	}
}

func cstrBatch(t *testing.T, env *testutil.Env, id, col string) string {
	t.Helper()
	var s *string
	if err := env.Pool.QueryRow(t.Context(), "SELECT "+col+"::text FROM resume_archive_batches WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatalf("read %s of batch %s: %v", col, id, err)
	}
	if s == nil {
		return ""
	}
	return *s
}

// What cannot be imported is refused with its own code and stores nothing (no batch row either).
func TestArchiveImportRefusals(t *testing.T) {
	env := testutil.New(t)
	nothing := func(what string) {
		t.Helper()
		if archiveRows(t, env) != 0 || archiveBatches(t, env) != 0 {
			t.Fatalf("%s stored something", what)
		}
	}

	wantErr(t, env.DoMultipart(t, full, "POST", archivePath+"/import", nil), 400, "RECRUIT_ARCHIVE_FILE_REQUIRED")
	wantErr(t, importArchive(t, env, full, "empty.xlsx", nil, nil), 400, "RECRUIT_ARCHIVE_FILE_REQUIRED")
	wantErr(t, importArchive(t, env, full, "a.pdf", []byte("%PDF"), nil), 400, "RECRUIT_ARCHIVE_FILE_TYPE")
	wantErr(t, importArchive(t, env, full, "noext", []byte("x"), nil), 400, "RECRUIT_ARCHIVE_FILE_TYPE")
	wantErr(t, importArchive(t, env, full, "a.xlsx", []byte("this is not a zip"), nil), 400, "RECRUIT_ARCHIVE_PARSE_FAILED")
	// no header: the right columns are missing
	noHeader := archiveXLSX(t, archiveSheet{"S", [][]any{{"岗位", "备注"}, {"Go", "x"}}})
	wantErr(t, importArchive(t, env, full, "n.xlsx", noHeader, nil), 400, "RECRUIT_ARCHIVE_EMPTY")
	// a header but no usable number
	noNumbers := archiveXLSX(t, archiveSheet{"S", [][]any{{"姓名", "电话"}, {"A", "无"}, {"B", "123"}}})
	wantErr(t, importArchive(t, env, full, "m.xlsx", noNumbers, nil), 400, "RECRUIT_ARCHIVE_EMPTY")
	// a header in the sixth row is not looked for
	late := archiveXLSX(t, archiveSheet{"S", [][]any{{"x"}, {"x"}, {"x"}, {"x"}, {"x"}, {"姓名", "电话"}, {"A", "13800001111"}}})
	wantErr(t, importArchive(t, env, full, "l.xlsx", late, nil), 400, "RECRUIT_ARCHIVE_EMPTY")
	// retention
	file := standardArchiveFile(t)
	for _, bad := range []string{"-1", "3651", "abc", "1.5"} {
		wantErr(t, importArchive(t, env, full, "r.xlsx", file, map[string]string{"retention_days": bad}), 400, "RECRUIT_ARCHIVE_RETENTION_INVALID")
	}
	// too many columns
	wide := []any{"姓名", "电话"}
	row := []any{"A", "13800001111"}
	for i := 0; i < 59; i++ {
		wide = append(wide, fmt.Sprintf("列%d", i))
		row = append(row, "x")
	}
	r := importArchive(t, env, full, "w.xlsx", archiveXLSX(t, archiveSheet{"S", [][]any{wide, row}}), nil)
	wantErr(t, r, 400, "RECRUIT_ARCHIVE_TOO_MANY_COLUMNS")
	if errDetails(t, r)["max"] != float64(60) {
		t.Errorf("details: %v", errDetails(t, r))
	}
	// too many rows
	var b strings.Builder
	b.WriteString("姓名,电话\n")
	for i := 0; i < 50001; i++ {
		fmt.Fprintf(&b, "P%d,139%08d\n", i, i)
	}
	r = importArchive(t, env, full, "big.csv", []byte(b.String()), nil)
	wantErr(t, r, 400, "RECRUIT_ARCHIVE_TOO_MANY_ROWS")
	if errDetails(t, r)["max"] != float64(50000) {
		t.Errorf("details: %v", errDetails(t, r))
	}
	nothing("a refused file")

	// the size limit (the body limit answers before anything is read: 413 with the code of the other uploads)
	huge := bytes.Repeat([]byte("a"), 21<<20)
	r = importArchive(t, env, full, "huge.csv", huge, nil)
	if r.Status != 413 || errCode(t, r) != "RECRUIT_FILE_TOO_LARGE" || errDetails(t, r)["max_mb"] != float64(20) {
		t.Fatalf("too large: %s", r)
	}
	nothing("a file that is too large")
	// a file over the limit that still fits the body limit (which has slack for the form) is refused all the same
	r = importArchive(t, env, full, "huge2.csv", bytes.Repeat([]byte("a"), 20<<20+1024), nil)
	if r.Status != 413 || errCode(t, r) != "RECRUIT_FILE_TOO_LARGE" {
		t.Fatalf("a little over the limit: %s", r)
	}
	nothing("a file a little over the limit")
}

// The same file twice is refused with the batch it already is; the library does not double. A file that differs
// by a byte is another file.
func TestArchiveImportRefusesTheSameFileTwice(t *testing.T) {
	env := testutil.New(t)
	file := standardArchiveFile(t)
	first := importArchive(t, env, full, "a.xlsx", file, nil)
	want(t, first, 201)
	id := first.Map(t)["batch_id"].(string)

	// under another name it is still the same file
	r := importArchive(t, env, full, "copy of a.xlsx", file, nil)
	wantErr(t, r, 409, "RECRUIT_ARCHIVE_DUPLICATE_FILE")
	if errDetails(t, r)["batch_id"] != id {
		t.Errorf("details: %v", errDetails(t, r))
	}
	if archiveRows(t, env) != 3 || archiveBatches(t, env) != 1 {
		t.Fatalf("the library doubled: rows %d batches %d", archiveRows(t, env), archiveBatches(t, env))
	}
	other := archiveXLSX(t, archiveSheet{"S", [][]any{{"姓名", "电话"}, {"赵六", "13700004444"}}})
	want(t, importArchive(t, env, full, "b.xlsx", other, nil), 201)
	if archiveBatches(t, env) != 2 {
		t.Fatal("another file must import")
	}
	// after the batch is deleted its file can be imported again
	want(t, env.Do(t, full, "DELETE", archivePath+"/batches/"+id, nil), 200)
	want(t, importArchive(t, env, full, "a.xlsx", file, nil), 201)
}

// Two imports of one file at the same time: one batch, one refusal (the unique index, not the check, decides).
func TestArchiveConcurrentImportOfOneFile(t *testing.T) {
	env := testutil.New(t)
	file := standardArchiveFile(t)
	const n = 4
	got := make(chan int, n)
	for i := 0; i < n; i++ {
		go func() { got <- importArchive(t, env, full, "same.xlsx", file, nil).Status }()
	}
	created, conflicts := 0, 0
	for i := 0; i < n; i++ {
		switch s := <-got; s {
		case 201:
			created++
		case 409:
			conflicts++
		default:
			t.Errorf("unexpected status %d", s)
		}
	}
	if created != 1 || conflicts != n-1 || archiveBatches(t, env) != 1 || archiveRows(t, env) != 3 {
		t.Fatalf("created %d conflicts %d batches %d rows %d", created, conflicts, archiveBatches(t, env), archiveRows(t, env))
	}
}

// The import is one transaction: when a row cannot be stored, the batch row goes with the rows that were written
// before it, and the answer is a stable code, never the database's words.
func TestArchiveImportIsAtomic(t *testing.T) {
	env := testutil.New(t)
	// a trigger refusing one phone number, like a constraint that fails on the Nth row
	env.Exec(t, `CREATE FUNCTION test_refuse_row() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'secret database words: refused row'; END $$`)
	env.Exec(t, `CREATE TRIGGER test_refuse_row BEFORE INSERT ON resume_archive FOR EACH ROW WHEN (NEW.phone_norm = '13800002222') EXECUTE FUNCTION test_refuse_row()`)
	t.Cleanup(func() {
		env.Exec(t, `DROP TRIGGER IF EXISTS test_refuse_row ON resume_archive`)
		env.Exec(t, `DROP FUNCTION IF EXISTS test_refuse_row()`)
	})

	r := importArchive(t, env, full, "a.xlsx", standardArchiveFile(t), nil) // the 13800002222 row is the second of three
	if r.Status != 500 || errCode(t, r) != "INTERNAL_ERROR" || strings.Contains(string(r.Body), "secret database words") {
		t.Fatalf("the failure must be an internal error without the database's words: %s", r)
	}
	if archiveRows(t, env) != 0 || archiveBatches(t, env) != 0 {
		t.Fatalf("a batch that failed halfway left rows %d, batches %d", archiveRows(t, env), archiveBatches(t, env))
	}
}

// Importing needs recruit:archive: anonymous 401; a recruiter (edit), a reader (view only) and a user with
// archive-view but not archive are all 403 and store nothing.
func TestArchiveImportPermissions(t *testing.T) {
	env := testutil.New(t)
	roleWithScope(t, env, "t_arch_read", "all", "recruit:view", "recruit:archive-view")
	roleWithScope(t, env, "t_arch_manage", "all", "recruit:view", "recruit:archive")
	reader := env.CreateUser(t, "u-arch-read", 0, "t_arch_read")
	manager := env.CreateUser(t, "u-arch-manage", 0, "t_arch_manage")
	file := standardArchiveFile(t)

	wantErr(t, importArchive(t, env, testutil.Anonymous, "a.xlsx", file, nil), 401, "UNAUTHORIZED")
	for name, who := range map[string]testutil.Identity{"recruiter": recA, "view only": recView, "no permission": noPerm, "archive-view only": reader} {
		if r := importArchive(t, env, who, "a.xlsx", file, nil); r.Status != 403 {
			t.Errorf("%s: %s", name, r)
		}
	}
	if archiveRows(t, env) != 0 || archiveBatches(t, env) != 0 {
		t.Fatal("a refused import stored something")
	}
	// recruit:archive alone is enough to import (it does not read), and the importer is recorded
	r := importArchive(t, env, manager, "a.xlsx", file, nil)
	want(t, r, 201)
	if by := cstrBatch(t, env, r.Map(t)["batch_id"].(string), "imported_by_user_id"); by != "u-arch-manage" {
		t.Errorf("imported by %q", by)
	}
	want(t, importArchive(t, env, testutil.Admin, "b.xlsx", archiveXLSX(t, archiveSheet{"S", [][]any{{"姓名", "电话"}, {"A", "13700001111"}}}), nil), 201)
}

// Retention at import: the default is three years, 0 is for good, 1 and 3650 are the ends; an import first clears
// the batches that had expired.
func TestArchiveImportRetention(t *testing.T) {
	env := testutil.New(t)
	rowsOf := func(n int) []byte {
		rows := [][]any{{"姓名", "电话"}}
		rows = append(rows, []any{"P", fmt.Sprintf("1390000%04d", n)})
		return archiveXLSX(t, archiveSheet{"S", rows})
	}
	days := func(r *testutil.Resp) float64 {
		t.Helper()
		want(t, r, 201)
		var d float64
		if err := env.Pool.QueryRow(t.Context(), `SELECT COALESCE(extract(epoch FROM expires_at - imported_at) / 86400, -1) FROM resume_archive_batches WHERE id = $1`,
			r.Map(t)["batch_id"]).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := days(importArchive(t, env, full, "a.xlsx", rowsOf(1), map[string]string{"retention_days": "0"})); d != -1 {
		t.Errorf("retention 0 is for good, got %v days", d)
	}
	if d := days(importArchive(t, env, full, "b.xlsx", rowsOf(2), map[string]string{"retention_days": "1"})); d < 0.99 || d > 1.01 {
		t.Errorf("1 day: %v", d)
	}
	if d := days(importArchive(t, env, full, "c.xlsx", rowsOf(3), map[string]string{"retention_days": "3650"})); d < 3649.9 || d > 3650.1 {
		t.Errorf("3650 days: %v", d)
	}
	if d := days(importArchive(t, env, full, "d.xlsx", rowsOf(4), map[string]string{"retention_days": " "})); d < 1094.9 || d > 1095.1 {
		t.Errorf("blank is the default: %v", d)
	}

	// an expired batch is cleared by the next import, and its file can be imported again
	r := importArchive(t, env, full, "e.xlsx", rowsOf(5), nil)
	want(t, r, 201)
	old := r.Map(t)["batch_id"].(string)
	env.Exec(t, `UPDATE resume_archive_batches SET imported_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`, old)
	r = importArchive(t, env, full, "e.xlsx", rowsOf(5), nil)
	want(t, r, 201)
	if r.Map(t)["purged_batches"].(float64) != 1 || env.QueryInt(t, `SELECT count(*) FROM resume_archive_batches WHERE id = $1`, old) != 0 {
		t.Errorf("the expired batch was not cleared first: %v", r.Map(t))
	}
}

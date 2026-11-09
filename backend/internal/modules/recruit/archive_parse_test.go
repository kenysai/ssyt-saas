package recruit

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// xlsxBook builds a workbook: each sheet is a list of rows of cell values (time.Time, numbers and strings as they
// are), written from A1 down.
func xlsxBook(t *testing.T, sheets map[string][][]any, order ...string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, name := range order {
		if i == 0 {
			_ = f.SetSheetName("Sheet1", name)
		} else if _, err := f.NewSheet(name); err != nil {
			t.Fatal(err)
		}
		for r, row := range sheets[name] {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
				if err := f.SetCellValue(name, cell, v); err != nil {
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

func parseOK(t *testing.T, kind string, data []byte) *ParsedArchive {
	t.Helper()
	p, err := ParseArchive(kind, data)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return p
}

func TestArchiveXLSXHeaderRowSheetsAndAliases(t *testing.T) {
	book := xlsxBook(t, map[string][][]any{
		"内部简历": {
			{"2023年面试记录"},
			{},
			{"日期", "姓名", "电话", "岗位", "备注"}, // the header is the third row
			{"2023-02-01", "张三", "13800001111", "Java", "好"},
			{},
			{"2023-02-02", "李四", "无", "Go", ""}, // no usable phone
			{"2023-02-03", "", "0086 138-0000-2222", "前端", "x"},
		},
		"附表": {
			{"说明"}, {"这里没有表头"},
		},
		"Vendors": {
			{"Name", "Mobile", "岗位", "Level"}, // aliases, any case
			{"Wang", 13900003333, "测试", "P6"},
		},
	}, "内部简历", "附表", "Vendors")
	p := parseOK(t, "xlsx", book)

	if len(p.Rows) != 3 || p.Skipped != 1 {
		t.Fatalf("rows=%d skipped=%d", len(p.Rows), p.Skipped)
	}
	wantSheets := []ArchiveSheetStat{
		{Sheet: "内部简历", Imported: 2, SkippedNoPhone: 1},
		{Sheet: "附表", Note: "no_header"},
		{Sheet: "Vendors", Imported: 1},
	}
	for i, w := range wantSheets {
		if p.Sheets[i] != w {
			t.Errorf("sheet %d: %+v, want %+v", i, p.Sheets[i], w)
		}
	}
	if strings.Join(p.Headers, ",") != "日期,姓名,电话,岗位,备注,Name,Mobile,Level" {
		t.Errorf("headers (the union, once each, in order): %v", p.Headers)
	}
	first := p.Rows[0]
	if first.PhoneNorm != "13800001111" || first.Name == nil || *first.Name != "张三" || first.Sheet != "内部简历" ||
		first.Data["岗位"] != "Java" || first.Data["电话"] != "13800001111" {
		t.Errorf("first row: %+v", first)
	}
	if second := p.Rows[1]; second.PhoneNorm != "13800002222" || second.PhoneRaw != "0086 138-0000-2222" || second.Name != nil {
		t.Errorf("a phone with a country code is normalised, a blank name is nil: %+v", second)
	}
	if _, has := p.Rows[1].Data["姓名"]; has {
		t.Error("an empty value is not stored")
	}
	if third := p.Rows[2]; third.PhoneNorm != "13900003333" || third.Data["Mobile"] != "13900003333" || third.Sheet != "Vendors" {
		t.Errorf("a number cell phone: %+v", third)
	}
}

// A header is only looked for in the first five rows, and needs both a phone and a name column.
func TestArchiveXLSXHeaderSearchWindow(t *testing.T) {
	rows := [][]any{{"x"}, {"x"}, {"x"}, {"x"}, {"姓名", "电话"}, {"A", "13800001111"}} // the header is the 5th row
	if p := parseOK(t, "xlsx", xlsxBook(t, map[string][][]any{"S": rows}, "S")); len(p.Rows) != 1 {
		t.Errorf("a header in the fifth row: %+v", p.Sheets)
	}
	rows = append([][]any{{"x"}}, rows...) // the 6th row
	if _, err := ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S": rows}, "S")); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("a header in the sixth row is not found: %v", err)
	}
	// phone without a name column is no header
	rows = [][]any{{"电话", "岗位"}, {"13800001111", "x"}}
	if _, err := ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S": rows}, "S")); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("a header without a name column: %v", err)
	}
}

// Cell values: whole numbers lose the ".0", dates follow their number format, text stays text.
func TestArchiveXLSXCellValues(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "S"
	_ = f.SetSheetName("Sheet1", sheet)
	for i, h := range []string{"姓名", "电话", "日期", "时间", "自定义", "数", "小数", "文本数", "是否"} {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, c, h)
	}
	set := func(col int, v any) {
		c, _ := excelize.CoordinatesToCellName(col, 2)
		if err := f.SetCellValue(sheet, c, v); err != nil {
			t.Fatal(err)
		}
	}
	set(1, "A")
	set(2, 13800001111.0)
	set(3, time.Date(2023, 5, 1, 0, 0, 0, 0, time.UTC))   // date alone
	set(4, time.Date(2023, 5, 1, 10, 30, 0, 0, time.UTC)) // date and time
	set(5, 45047)                                         // 2023-05-01 as a serial, given a custom date format below
	set(6, 5.0)
	set(7, 3.5)
	set(8, "00123") // a text that looks like a number keeps its leading zeros
	set(9, true)
	custom := "yyyy/mm/dd"
	style, err := f.NewStyle(&excelize.Style{CustomNumFmt: &custom})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStyle(sheet, "E2", "E2", style); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	p := parseOK(t, "xlsx", buf.Bytes())
	d := p.Rows[0].Data
	want := map[string]string{
		"电话": "13800001111", "日期": "2023-05-01", "时间": "2023-05-01 10:30", "自定义": "2023-05-01",
		"数": "5", "小数": "3.5", "文本数": "00123", "是否": "true",
	}
	for k, v := range want {
		if d[k] != v {
			t.Errorf("%s = %q, want %q", k, d[k], v)
		}
	}
}

func TestArchiveXLSXBrokenFiles(t *testing.T) {
	for name, data := range map[string][]byte{"garbage": []byte("not a zip at all"), "empty": nil, "zip of nothing": []byte("PK\x03\x04")} {
		if _, err := ParseArchive("xlsx", data); !errors.Is(err, ErrArchiveParseFailed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParseArchive("pdf", []byte("x")); !errors.Is(err, ErrArchiveFileType) {
		t.Errorf("unknown kind: %v", err)
	}
	// a book with a sheet and no data
	if _, err := ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S": {{"姓名", "电话"}}}, "S")); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("a header only: %v", err)
	}
}

func TestArchiveColumnLimit(t *testing.T) {
	row := []any{"姓名", "电话"}
	for i := 0; i < ArchiveMaxColumns-2; i++ {
		row = append(row, fmt.Sprintf("列%d", i))
	}
	data := append([]any{"A", "13800001111"}, make([]any, ArchiveMaxColumns-2)...)
	if _, err := ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S": {row, data}}, "S")); err != nil {
		t.Fatalf("exactly the limit: %v", err)
	}
	row = append(row, "一列太多")
	_, err := ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S": {row, data}}, "S"))
	var de *detailedError
	if !errors.Is(err, ErrArchiveTooManyColumns) || !errors.As(err, &de) || de.Details["max"] != ArchiveMaxColumns {
		t.Errorf("one column over: %v", err)
	}
	// the limit is on the file, not on a sheet: two sheets with 31 columns each that differ
	a, b := []any{"姓名", "电话"}, []any{"姓名", "电话"}
	for i := 0; i < 31; i++ {
		a = append(a, fmt.Sprintf("甲%d", i))
		b = append(b, fmt.Sprintf("乙%d", i))
	}
	rowOf := func(h []any) []any { return append([]any{"A", "13800001111"}, make([]any, len(h)-2)...) }
	_, err = ParseArchive("xlsx", xlsxBook(t, map[string][][]any{"S1": {a, rowOf(a)}, "S2": {b, rowOf(b)}}, "S1", "S2"))
	if !errors.Is(err, ErrArchiveTooManyColumns) {
		t.Errorf("two sheets together over the limit: %v", err)
	}
}

func csvText(rows ...string) []byte { return []byte(strings.Join(rows, "\n")) }

func TestArchiveCSVEncodings(t *testing.T) {
	text := csvText("姓名,电话,岗位", "张三,13800001111,Java 工程师", `"李,四",13800002222,"多行
备注"`)
	want := func(p *ParsedArchive) {
		t.Helper()
		if len(p.Rows) != 2 || p.Rows[0].Data["岗位"] != "Java 工程师" || *p.Rows[1].Name != "李,四" || p.Rows[1].Data["岗位"] != "多行\n备注" || p.Rows[0].Sheet != "CSV" {
			t.Fatalf("rows: %+v", p.Rows)
		}
	}
	want(parseOK(t, "csv", text))
	want(parseOK(t, "csv", append([]byte{0xEF, 0xBB, 0xBF}, text...))) // a byte order mark
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes(text)      // what a Chinese Excel writes
	if err != nil {
		t.Fatal(err)
	}
	want(parseOK(t, "csv", gb))
	gbk, _ := simplifiedchinese.GBK.NewEncoder().Bytes(text)
	want(parseOK(t, "csv", gbk))

	// bytes that are neither: refused, never stored garbled
	for name, bad := range map[string][]byte{
		"truncated gb18030": append(append([]byte{}, gb...), 0x81),
		"utf-16":            {0xFF, 0xFE, 'a', 0},
		"binary":            {0x81, 0x20, 0xFE, 0x00, 0x81},
	} {
		if _, err := ParseArchive("csv", bad); !errors.Is(err, ErrArchiveEncoding) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestArchiveCSVShapes(t *testing.T) {
	// ragged rows, blank lines, a trailing newline, spaces around values, \r\n
	p := parseOK(t, "csv", []byte("姓名,电话,备注\r\n A , 138 0000 1111 , x \r\n\r\nB,13800002222\r\n,\r\nC,abc,y\r\n"))
	if len(p.Rows) != 2 || p.Skipped != 1 {
		t.Fatalf("rows=%d skipped=%d", len(p.Rows), p.Skipped)
	}
	if r := p.Rows[0]; r.PhoneNorm != "13800001111" || *r.Name != "A" || r.Data["备注"] != "x" {
		t.Errorf("trimmed: %+v", r)
	}
	if _, has := p.Rows[1].Data["备注"]; has {
		t.Error("a missing trailing cell is not stored")
	}
	if p.Sheets[0] != (ArchiveSheetStat{Sheet: "CSV", Imported: 2, SkippedNoPhone: 1}) {
		t.Errorf("sheet: %+v", p.Sheets[0])
	}

	if _, err := ParseArchive("csv", nil); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("empty file: %v", err)
	}
	if _, err := ParseArchive("csv", csvText("岗位,备注", "x,y")); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("no phone and name columns: %v", err)
	}
	if _, err := ParseArchive("csv", csvText("姓名,电话", "A,12345")); !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("only unusable phones: %v", err)
	}
	// a quote that never closes is read leniently, not a crash
	if _, err := ParseArchive("csv", csvText("姓名,电话", `"A,13800001111`)); err != nil && !errors.Is(err, ErrArchiveParseFailed) && !errors.Is(err, ErrArchiveEmpty) {
		t.Errorf("a broken quote: %v", err)
	}
}

func TestArchiveRowLimit(t *testing.T) {
	build := func(n int) []byte {
		var b strings.Builder
		b.WriteString("姓名,电话\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "P%d,139%08d\n", i, i)
		}
		return []byte(b.String())
	}
	p := parseOK(t, "csv", build(ArchiveMaxRows))
	if len(p.Rows) != ArchiveMaxRows {
		t.Fatalf("at the limit: %d rows", len(p.Rows))
	}
	_, err := ParseArchive("csv", build(ArchiveMaxRows+1))
	var de *detailedError
	if !errors.Is(err, ErrArchiveTooManyRows) || !errors.As(err, &de) || de.Details["max"] != ArchiveMaxRows {
		t.Fatalf("one over the limit: %v", err)
	}
	// rows that are skipped do not count against the limit of imported rows, but the scan of a file is bounded too
	var b strings.Builder
	b.WriteString("姓名,电话\nA,13800001111\n")
	for i := 0; i < archiveMaxScannedRows; i++ {
		b.WriteString("x,y\n")
	}
	if _, err := ParseArchive("csv", []byte(b.String())); !errors.Is(err, ErrArchiveTooManyRows) {
		t.Errorf("a file of endless junk rows: %v", err)
	}
}

func TestArchiveCellLimitsAndNUL(t *testing.T) {
	long := strings.Repeat("长", archiveMaxCellRunes+10)
	p := parseOK(t, "csv", csvText("姓名,电话,备注,"+strings.Repeat("H", archiveMaxHeaderRunes+20),
		"A\x00B,13800001111,"+long+",v"))
	r := p.Rows[0]
	if r.Data["备注"] != strings.Repeat("长", archiveMaxCellRunes) || p.Truncated != 1 {
		t.Errorf("cell cut at the limit: %d runes, truncated=%d", len([]rune(r.Data["备注"])), p.Truncated)
	}
	if *r.Name != "AB" {
		t.Errorf("NUL removed: %q", *r.Name)
	}
	if got := p.Headers[3]; len([]rune(got)) != archiveMaxHeaderRunes {
		t.Errorf("a header is cut at %d: %d", archiveMaxHeaderRunes, len([]rune(got)))
	}
	// the name and the raw phone have the columns' sizes
	p = parseOK(t, "csv", csvText("姓名,电话", strings.Repeat("名", 100)+",13800001111"))
	if n := len([]rune(*p.Rows[0].Name)); n != archiveMaxNameRunes {
		t.Errorf("name length %d", n)
	}
}

func TestArchiveDuplicateHeaderKeepsTheLaterValueUnlessEmpty(t *testing.T) {
	p := parseOK(t, "csv", csvText("姓名,电话,岗位,岗位", "A,13800001111,前,后", "B,13800002222,前,"))
	if p.Rows[0].Data["岗位"] != "后" || p.Rows[1].Data["岗位"] != "前" {
		t.Errorf("%v %v", p.Rows[0].Data, p.Rows[1].Data)
	}
	if len(p.Headers) != 3 {
		t.Errorf("headers: %v", p.Headers)
	}
}

func TestIsDateFormat(t *testing.T) {
	for code, want := range map[string]bool{
		"yyyy-mm-dd": true, "yyyy/m/d": true, "m/d/yy h:mm": true, "[$-F800]dddd, mmmm dd, yyyy": true, "h:mm:ss": true,
		"[h]:mm:ss": true, "yyyy年m月d日": true, `"周"d`: true, "General": false, "0.00": false, "#,##0": false, "0%": false,
		`0.00"d"`: false, "[Red]0.00": false, `0\d`: false, "0.00_)": false, "0.00;yyyy": false, "": false,
	} {
		if got := isDateFormat(code); got != want {
			t.Errorf("isDateFormat(%q) = %v, want %v", code, got, want)
		}
	}
	for id, want := range map[int]bool{0: false, 1: false, 13: false, 14: true, 22: true, 23: false, 26: false, 27: true, 36: true, 37: false, 44: false, 45: true, 47: true, 49: false, 50: true, 58: true, 59: false} {
		if builtinDateFormat(id) != want {
			t.Errorf("builtinDateFormat(%d) = %v", id, !want)
		}
	}
}

func TestFormatArchiveNumberAndDate(t *testing.T) {
	for in, want := range map[float64]string{13800001111: "13800001111", 5: "5", 0: "0", -3: "-3", 3.5: "3.5", 0.1: "0.1", 1e20: "100000000000000000000", 1234567.25: "1234567.25"} {
		if got := formatArchiveNumber(in); got != want {
			t.Errorf("formatArchiveNumber(%v) = %q, want %q", in, got, want)
		}
	}
	at := func(h, m, s int) time.Time { return time.Date(2023, 5, 1, h, m, s, 0, time.UTC) }
	if got := formatArchiveDate(45047, at(0, 0, 0)); got != "2023-05-01" {
		t.Errorf("date: %s", got)
	}
	if got := formatArchiveDate(45047.4, at(9, 36, 30)); got != "2023-05-01 09:36" {
		t.Errorf("date and time (the seconds are dropped, as rims does): %s", got)
	}
	if got := formatArchiveDate(0.5, time.Date(1899, 12, 30, 12, 0, 0, 0, time.UTC)); got != "12:00:00" {
		t.Errorf("time of day: %s", got)
	}
}

// a few KB of sparse cells in the last column of many rows used to make excelize pad every row to 16384 columns
// (15 GB allocated for 1000 rows): the sheet is refused before any row is materialised.
func TestArchiveHostileSparseXLSXIsRefusedWithBoundedMemory(t *testing.T) {
	// Write sparse worksheet XML directly. SetCellValue(XFD, row) expands each row
	// to 16384 cells, exhausting CI memory before the parser under test even runs.
	base := xlsxBook(t, map[string][][]any{"Sheet1": {{"placeholder"}}}, "Sheet1")
	r, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range r.File {
		dst, err := w.Create(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		if entry.Name == "xl/worksheets/sheet1.xml" {
			var sheet strings.Builder
			sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:XFD1000"/><sheetData>`)
			for row := 1; row <= 1000; row++ {
				fmt.Fprintf(&sheet, `<row r="%d"><c r="XFD%d" t="inlineStr"><is><t>x</t></is></c></row>`, row, row)
			}
			sheet.WriteString(`</sheetData></worksheet>`)
			if _, err := io.WriteString(dst, sheet.String()); err != nil {
				t.Fatal(err)
			}
		} else {
			src, err := entry.Open()
			if err != nil {
				t.Fatal(err)
			}
			_, err = io.Copy(dst, src)
			src.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	_, err = ParseArchive("xlsx", buf.Bytes())
	runtime.ReadMemStats(&after)
	var de *detailedError
	if !errors.Is(err, ErrArchiveTooManyColumns) || !errors.As(err, &de) {
		t.Fatalf("hostile sheet: %v", err)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 100<<20 {
		t.Errorf("allocated %d MB for a %d byte file", grew>>20, buf.Len())
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

// a CSV row of nothing but commas is as wide as the file is long: the width is bounded too.
func TestArchiveHostileWideCSVIsRefused(t *testing.T) {
	data := []byte("姓名,电话\nA,13800001111" + strings.Repeat(",", 5000) + "x\n")
	if _, err := ParseArchive("csv", data); !errors.Is(err, ErrArchiveTooManyColumns) {
		t.Errorf("a wide csv row: %v", err)
	}
}

package recruit

import (
	"archive/zip"
	"bytes"
	csvreader "encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Reading the file of the historical resume library (an .xlsx with several sheets, or a .csv) into rows, as pure code
// (no database). It follows rims' resume_archive.py: the header row is searched for in the first rows of each sheet
// (a row with a phone alias and a name alias), every other row becomes a record {header: value} (empty values are
// not stored), a row without a valid mainland mobile number is counted as skipped. What differs is on purpose: the
// limits (rims reads any file whole), the CSV encoding (UTF-8 or GB18030, never silently garbled), and dates (read from
// the number format of the cell, not from whatever the library formats them as).

const (
	// ArchiveMaxFileBytes is the size of an import file.
	ArchiveMaxFileBytes = 20 << 20
	// ArchiveMaxRows is how many records one import may hold.
	ArchiveMaxRows = 50000
	// ArchiveMaxColumns is how many distinct headers a file may have (all its sheets together).
	ArchiveMaxColumns = 60
	// archiveMaxScannedRows bounds the rows looked at (blank and skipped ones included).
	archiveMaxScannedRows = 5 * ArchiveMaxRows
	// archiveMaxSheetColumns is the widest a sheet or CSV row may be (column IV), however few headers it names: excelize
	// pads every row to its last cell, so one cell far to the right of each row would cost 16384 strings per row.
	archiveMaxSheetColumns = 256
	// archiveMaxCells bounds the cells holding a value (all sheets together) before any row is materialised.
	archiveMaxCells       = ArchiveMaxRows * ArchiveMaxColumns
	archiveMaxCellRunes   = 2000
	archiveMaxHeaderRunes = 100
	archiveHeaderScanRows = 5
	archiveMaxNameRunes   = 64
	archiveMaxPhoneRunes  = 64
	archiveMaxSheetRunes  = 32
	// an xlsx is a zip: the unpacked size is bounded too (a compression bomb)
	archiveUnzipLimit    = 200 << 20
	archiveUnzipXMLLimit = 64 << 20

	archiveNoHeaderNote = "no_header"
	archiveCSVSheet     = "CSV"
)

// the ways a header can name the phone number and the name (compared without case)
var (
	archivePhoneHeaders = map[string]bool{"电话": true, "手机号": true, "手机": true, "联系电话": true, "phone": true, "mobile": true}
	archiveNameHeaders  = map[string]bool{"姓名": true, "名字": true, "候选人": true, "name": true}
)

// ArchiveRow is one record of the library.
type ArchiveRow struct {
	PhoneNorm string
	PhoneRaw  string
	Name      *string
	Sheet     string
	Data      map[string]string
}

// ArchiveSheetStat is what became of one sheet; Note is a stable code (no_header) the frontend words.
type ArchiveSheetStat struct {
	Sheet          string `json:"sheet"`
	Imported       int    `json:"imported"`
	SkippedNoPhone int    `json:"skipped_no_phone"`
	Note           string `json:"note,omitempty"`
}

// ParsedArchive is the whole file.
type ParsedArchive struct {
	Rows      []ArchiveRow
	Sheets    []ArchiveSheetStat
	Headers   []string // every header of the file, once each, in order of appearance
	Skipped   int
	Truncated int // cells cut at the limit
}

// ParseArchive reads an .xlsx ("xlsx") or .csv ("csv") file.
func ParseArchive(kind string, data []byte) (*ParsedArchive, error) {
	p := &archiveParser{out: &ParsedArchive{}, seen: map[string]bool{}}
	var err error
	switch kind {
	case "xlsx":
		err = p.readXLSX(data)
	case "csv":
		err = p.readCSV(data)
	default:
		err = ErrArchiveFileType
	}
	if err != nil {
		return nil, err
	}
	if len(p.out.Rows) == 0 {
		return nil, ErrArchiveEmpty
	}
	return p.out, nil
}

type archiveParser struct {
	out     *ParsedArchive
	seen    map[string]bool
	scanned int
}

// ---------------------------------------------------------------- a sheet as a grid of texts

// addSheet reads one sheet (rows of cell texts, "" = empty) the way rims' _parse_sheet does.
func (p *archiveParser) addSheet(name string, grid [][]string) error {
	if len(grid) == 0 {
		return nil
	}
	name = truncateRunes(name, archiveMaxSheetRunes)
	hdr := -1
	for i := 0; i < len(grid) && i < archiveHeaderScanRows; i++ {
		var phone, nm bool
		for _, c := range grid[i] {
			c = strings.ToLower(strings.TrimSpace(c))
			phone = phone || archivePhoneHeaders[c]
			nm = nm || archiveNameHeaders[c]
		}
		if phone && nm {
			hdr = i
			break
		}
	}
	if hdr < 0 {
		p.out.Sheets = append(p.out.Sheets, ArchiveSheetStat{Sheet: name, Note: archiveNoHeaderNote})
		return nil
	}

	type column struct {
		idx  int
		name string
	}
	var cols []column
	phoneIdx, nameIdx := -1, -1
	for idx, h := range grid[hdr] {
		h = strings.TrimSpace(cleanText(h))
		if h == "" {
			continue
		}
		h = truncateRunes(h, archiveMaxHeaderRunes)
		cols = append(cols, column{idx, h})
		lower := strings.ToLower(h)
		if phoneIdx < 0 && archivePhoneHeaders[lower] {
			phoneIdx = idx
		}
		if nameIdx < 0 && archiveNameHeaders[lower] {
			nameIdx = idx
		}
		if !p.seen[h] {
			if len(p.out.Headers) >= ArchiveMaxColumns {
				return archiveTooManyColumns(ArchiveMaxColumns)
			}
			p.seen[h] = true
			p.out.Headers = append(p.out.Headers, h)
		}
	}

	stat := ArchiveSheetStat{Sheet: name}
	cell := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return row[idx]
	}
	for _, row := range grid[hdr+1:] {
		if p.scanned++; p.scanned > archiveMaxScannedRows {
			return archiveTooManyRows(ArchiveMaxRows)
		}
		if blankRow(row) {
			continue
		}
		rawPhone := strings.TrimSpace(cell(row, phoneIdx))
		norm := NormalizePhone(rawPhone)
		if !isMobile(norm) {
			stat.SkippedNoPhone++
			p.out.Skipped++
			continue
		}
		data := make(map[string]string, len(cols))
		for _, c := range cols {
			v := strings.TrimSpace(cleanText(cell(row, c.idx)))
			if v == "" {
				continue
			}
			if utf8.RuneCountInString(v) > archiveMaxCellRunes {
				v = truncateRunes(v, archiveMaxCellRunes)
				p.out.Truncated++
			}
			data[c.name] = v
		}
		var nm *string
		if v := truncateRunes(strings.TrimSpace(cleanText(cell(row, nameIdx))), archiveMaxNameRunes); v != "" {
			nm = &v
		}
		if len(p.out.Rows) >= ArchiveMaxRows {
			return archiveTooManyRows(ArchiveMaxRows)
		}
		p.out.Rows = append(p.out.Rows, ArchiveRow{
			PhoneNorm: norm, PhoneRaw: truncateRunes(cleanText(rawPhone), archiveMaxPhoneRunes), Name: nm, Sheet: name, Data: data,
		})
		stat.Imported++
	}
	p.out.Sheets = append(p.out.Sheets, stat)
	return nil
}

func blankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// cleanText drops the NUL characters that Postgres cannot store.
func cleanText(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// ---------------------------------------------------------------- csv

func (p *archiveParser) readCSV(data []byte) error {
	text, err := decodeCSV(data)
	if err != nil {
		return err
	}
	r := csvreader.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var grid [][]string
	cells := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ErrArchiveParseFailed
		}
		if len(grid) > archiveMaxScannedRows+archiveHeaderScanRows {
			return archiveTooManyRows(ArchiveMaxRows)
		}
		width := len(rec)
		for width > 0 && rec[width-1] == "" {
			width--
		}
		if width > archiveMaxSheetColumns {
			return archiveTooManyColumns(archiveMaxSheetColumns)
		}
		if cells += width; cells > archiveMaxCells {
			return archiveTooManyRows(ArchiveMaxRows)
		}
		grid = append(grid, rec[:width])
	}
	return p.addSheet(archiveCSVSheet, grid)
}

// decodeCSV turns the bytes of a CSV into text: UTF-8 (a byte order mark dropped), or else GB18030 (what a Chinese
// Excel writes), and an error when neither fits (UTF-16, or something else) instead of garbled text.
func decodeCSV(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(data) >= 2 && (data[0] == 0xFF && data[1] == 0xFE || data[0] == 0xFE && data[1] == 0xFF) {
		return "", ErrArchiveEncoding // UTF-16
	}
	if utf8.Valid(data) {
		return string(data), nil
	}
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err != nil || bytes.ContainsRune(out, utf8.RuneError) {
		return "", ErrArchiveEncoding
	}
	return string(out), nil
}

// ---------------------------------------------------------------- xlsx

func (p *archiveParser) readXLSX(data []byte) error {
	if err := checkXLSXShape(data); err != nil {
		return err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: archiveUnzipLimit, UnzipXMLSizeLimit: archiveUnzipXMLLimit})
	if err != nil {
		return ErrArchiveParseFailed
	}
	defer f.Close()
	cells := &xlsxCells{f: f, dateStyle: map[int]bool{}}
	for _, sheet := range f.GetSheetList() {
		grid, err := cells.grid(sheet)
		if err != nil {
			return err
		}
		if err := p.addSheet(sheet, grid); err != nil {
			return err
		}
	}
	return nil
}

// checkXLSXShape reads the cell references of every worksheet as a stream, before excelize materialises any row, and
// refuses a workbook with a cell beyond column archiveMaxSheetColumns or more than archiveMaxCells cells holding a
// value. The sheet dimension is not used: a file can state any dimension it likes.
func checkXLSXShape(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ErrArchiveParseFailed
	}
	cells := 0
	var unzipped int64
	for _, zf := range zr.File {
		if !strings.HasPrefix(zf.Name, "xl/worksheets/") || !strings.HasSuffix(zf.Name, ".xml") {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return ErrArchiveParseFailed
		}
		n, err := scanSheetCells(io.LimitReader(rc, archiveUnzipXMLLimit+1), &cells)
		rc.Close()
		if err != nil {
			return err
		}
		if unzipped += n; unzipped > archiveUnzipLimit || n > archiveUnzipXMLLimit {
			return ErrArchiveParseFailed
		}
	}
	return nil
}

// scanSheetCells counts the cells with a value of one worksheet into *cells and returns how many bytes it read.
func scanSheetCells(r io.Reader, cells *int) (int64, error) {
	cr := &countingReader{r: r}
	dec := xml.NewDecoder(cr)
	col, cellCol := 0, 0
	var content bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return cr.n, nil
		}
		if err != nil {
			return cr.n, ErrArchiveParseFailed
		}
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "row":
				cellCol = 0
			case "c":
				cellCol++
				content = false
				for _, a := range el.Attr {
					if a.Name.Local == "r" {
						if c, _, err := excelize.CellNameToCoordinates(a.Value); err == nil {
							cellCol = c
						}
					}
				}
				col = cellCol
			case "v", "is", "f":
				content = true
			}
		case xml.EndElement:
			if el.Name.Local == "c" && content {
				content = false
				if col > archiveMaxSheetColumns {
					return cr.n, archiveTooManyColumns(archiveMaxSheetColumns)
				}
				if *cells++; *cells > archiveMaxCells {
					return cr.n, archiveTooManyRows(ArchiveMaxRows)
				}
			}
		}
	}
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// xlsxCells reads the cells of a workbook as texts the way openpyxl hands them to rims: a number that is a whole
// number is written without a decimal point, a cell whose number format is a date is written as a date.
type xlsxCells struct {
	f         *excelize.File
	dateStyle map[int]bool // style id -> is a date format
}

func (x *xlsxCells) grid(sheet string) ([][]string, error) {
	if dim, err := x.f.GetSheetDimension(sheet); err == nil {
		if _, end, ok := strings.Cut(dim, ":"); ok {
			if _, row, err := excelize.CellNameToCoordinates(end); err == nil && row > archiveMaxScannedRows+archiveHeaderScanRows {
				return nil, archiveTooManyRows(ArchiveMaxRows)
			}
		}
	}
	rows, err := x.f.Rows(sheet)
	if err != nil {
		return nil, ErrArchiveParseFailed
	}
	defer rows.Close()
	var grid [][]string
	for r := 1; rows.Next(); r++ {
		raw, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, ErrArchiveParseFailed
		}
		if r > archiveMaxScannedRows+archiveHeaderScanRows {
			return nil, archiveTooManyRows(ArchiveMaxRows)
		}
		row := make([]string, len(raw))
		for c, v := range raw {
			row[c] = x.text(sheet, c+1, r, v)
		}
		grid = append(grid, row)
	}
	return grid, nil
}

// text is the text of a cell whose raw value (the one stored in the file) is raw.
func (x *xlsxCells) text(sheet string, col, row int, raw string) string {
	if raw == "" {
		return ""
	}
	num, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return raw // text, or a date stored as text
	}
	name, err := excelize.CoordinatesToCellName(col, row)
	if err != nil {
		return raw
	}
	typ, err := x.f.GetCellType(sheet, name)
	if err != nil {
		return raw
	}
	switch typ {
	case excelize.CellTypeBool:
		return strconv.FormatBool(raw != "0")
	case excelize.CellTypeUnset, excelize.CellTypeNumber:
		if x.isDate(sheet, name) {
			if t, err := excelize.ExcelDateToTime(num, false); err == nil {
				return formatArchiveDate(num, t)
			}
		}
		return formatArchiveNumber(num)
	}
	return raw // a text that looks like a number (a phone number stored as text)
}

// isDate says whether the number format of a cell is a date or time.
func (x *xlsxCells) isDate(sheet, name string) bool {
	id, err := x.f.GetCellStyle(sheet, name)
	if err != nil {
		return false
	}
	if v, ok := x.dateStyle[id]; ok {
		return v
	}
	date := false
	if st, err := x.f.GetStyle(id); err == nil && st != nil {
		if st.CustomNumFmt != nil {
			date = isDateFormat(*st.CustomNumFmt)
		} else {
			date = builtinDateFormat(st.NumFmt)
		}
	}
	x.dateStyle[id] = date
	return date
}

// builtinDateFormat is the ids of the date and time formats Excel has built in (the East Asian ones included).
func builtinDateFormat(id int) bool {
	return id >= 14 && id <= 22 || id >= 27 && id <= 36 || id >= 45 && id <= 47 || id >= 50 && id <= 58
}

// isDateFormat reports whether a custom number format code is a date or time: after the first section is cut out and
// quoted text, brackets and escaped characters are removed, it holds a d, m, y, h or s (openpyxl's rule).
func isDateFormat(code string) bool {
	code, _, _ = strings.Cut(code, ";")
	var b strings.Builder
	inQuote, inBracket := false, false
	rs := []rune(code)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case inQuote:
			inQuote = r != '"'
		case inBracket:
			inBracket = r != ']'
		case r == '"':
			inQuote = true
		case r == '[':
			inBracket = true
		case r == '\\' || r == '_':
			i++ // the next character is a literal / a width spacer
		default:
			b.WriteRune(r)
		}
	}
	return strings.ContainsAny(b.String(), "dmhysDMHYS")
}

// formatArchiveDate writes a date cell like rims: the date alone when there is no time of day, otherwise
// "YYYY-MM-DD HH:MM"; a time without a date is "HH:MM:SS".
func formatArchiveDate(serial float64, t time.Time) string {
	if serial < 1 {
		return t.Format("15:04:05")
	}
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04")
}

// formatArchiveNumber writes a number cell: a whole number without a decimal point (13800001111, not 1.3800001111e+10).
func formatArchiveNumber(f float64) string {
	if f == float64(int64(f)) && f > -1e15 && f < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

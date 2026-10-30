package report

import (
	"errors"
	"testing"
)

func TestFilterHelpers(t *testing.T) {
	f := map[string]any{"a": float64(3), "b": "7", "c": "x", "m": "2026-07"}
	if filterInt(f, "a") != 3 || filterInt(f, "b") != 7 || filterInt(f, "c") != 0 || filterInt(f, "z") != 0 {
		t.Fatal("filterInt")
	}
	if filterString(f, "m") != "2026-07" || filterString(f, "z") != "" {
		t.Fatal("filterString")
	}
}

func TestFetchAllWalksPages(t *testing.T) {
	calls := 0
	got, err := fetchAll(func(page int) (*Paged[int], error) {
		calls++
		return &Paged[int]{Items: []int{page}, TotalPages: 3}, nil
	})
	if err != nil || calls != 3 || len(got) != 3 {
		t.Fatalf("calls=%d got=%v err=%v", calls, got, err)
	}
	_, err = fetchAll(func(page int) (*Paged[int], error) { return nil, errors.New("x") })
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExportRequiresStoreAndValidFormat(t *testing.T) {
	s := &Service{}
	if _, err := s.Export(nil, &ExportRequest{ReportType: "x"}); !errors.Is(err, ErrExportNotConfigured) {
		t.Fatal(err)
	}
	s.exports = NewExportStore(t.TempDir())
	if _, err := s.Export(nil, &ExportRequest{ReportType: "x", Format: "pdf"}); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatal(err)
	}
}

func TestSafeTablePrefixesFormulaCells(t *testing.T) {
	in := Table{
		Sheet:   "T",
		Columns: []string{"Name", "Note"},
		Rows: [][]any{
			{"=cmd|' /C calc'!A0", "+123"},
			{"-456", "@SUM(A1:A2)"},
			{"\t=1+1", "normal"},
			{42, nil},
		},
	}
	out := safeTable(in)
	if out.Rows[0][0] != "'=cmd|' /C calc'!A0" || out.Rows[0][1] != "'+123" {
		t.Fatalf("row 0 not sanitized: %v", out.Rows[0])
	}
	if out.Rows[1][0] != "'-456" || out.Rows[1][1] != "'@SUM(A1:A2)" {
		t.Fatalf("row 1 not sanitized: %v", out.Rows[1])
	}
	if out.Rows[2][0] != "'\t=1+1" || out.Rows[2][1] != "normal" {
		t.Fatalf("row 2 unexpected: %v", out.Rows[2])
	}
	if out.Rows[3][0] != 42 || out.Rows[3][1] != nil {
		t.Fatalf("row 3 non-string altered: %v", out.Rows[3])
	}
}

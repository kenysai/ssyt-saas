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

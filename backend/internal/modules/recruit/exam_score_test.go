package recruit

import "testing"

func TestRecommendationThresholds(t *testing.T) {
	for _, c := range []struct {
		got, full, hire, caution int
		want                     string
	}{
		{100, 100, 70, 50, RecHire},
		{70, 100, 70, 50, RecHire},
		{69, 100, 70, 50, RecCaution},
		{50, 100, 70, 50, RecCaution},
		{49, 100, 70, 50, RecReject},
		{0, 100, 70, 50, RecReject},
		{14, 20, 70, 50, RecHire}, // 70 % of 20
		{13, 20, 70, 50, RecCaution},
		{9, 20, 70, 50, RecReject},
		{80, 100, 90, 60, RecCaution}, // own thresholds
		{90, 100, 90, 60, RecHire},
		{59, 100, 90, 60, RecReject},
		{75, 100, 50, 50, RecHire}, // caution >= hire: both are ignored, the defaults apply
		{69, 100, 50, 50, RecCaution},
		{75, 100, 0, 0, RecHire}, // zero hire threshold is ignored
		{75, 100, 101, 10, RecHire},
		{0, 0, 70, 50, RecReject}, // nothing to score
	} {
		if got := recommendationFor(c.got, c.full, c.hire, c.caution); got != c.want {
			t.Errorf("%d/%d with %d/%d: got %s, want %s", c.got, c.full, c.hire, c.caution, got, c.want)
		}
	}
}

func TestExamTotalsAddUpPerQuestionAndDimension(t *testing.T) {
	p := ExamPaper{Questions: []ExamQuestion{
		{ID: 1, Dimension: DimBasics, Score: 20},
		{ID: 2, Dimension: DimBasics, Score: 30},
		{ID: 3, Dimension: DimResume, Score: 50},
	}}
	total, full, dims := examTotals(p, map[int]int{1: 20, 2: 10, 3: 25})
	if total != 55 || full != 100 {
		t.Fatalf("total %d/%d", total, full)
	}
	if dims[DimBasics] != (dimScore{30, 50}) || dims[DimResume] != (dimScore{25, 50}) {
		t.Fatalf("dimensions %v", dims)
	}
	// a score above the question's full score, a negative one and a missing one never distort the total
	total, _, _ = examTotals(p, map[int]int{1: 99, 2: -5})
	if total != 20 {
		t.Fatalf("clamped total %d, want 20", total)
	}
}

func TestSubjectiveIDs(t *testing.T) {
	p := ExamPaper{Questions: []ExamQuestion{{ID: 1, Type: QSingle}, {ID: 2, Type: QShort}, {ID: 3, Type: QMultiple}, {ID: 4, Type: QCode}}}
	got := subjectiveIDs(p)
	if len(got) != 2 || got[0] != 2 || got[1] != 4 {
		t.Fatalf("got %v", got)
	}
}

package recruit

import (
	"strings"
	"testing"
)

func TestExamSignals(t *testing.T) {
	p := ExamPaper{Questions: []ExamQuestion{{ID: 1, Type: QShort}, {ID: 2, Type: QCode}, {ID: 3, Type: QShort}}}
	long := strings.Repeat("长", 200)
	answers := map[string]any{"1": long, "2": strings.Repeat("c", 120), "3": "短答案"}
	in := &examIntegrity{Pastes: []examPaste{{Q: 1, Len: 200}, {Q: 2, Len: 60}, {Q: 3, Len: 3}, {Q: 9, Len: 500}}}
	used := 1900
	s := computeExamSignals(p, answers, in, 12, 1800, &used)
	if s.LateSeconds != 12 || s.TimeUsedSeconds != 1800 {
		t.Errorf("clock %+v", s)
	}
	if s.ClientUsedGap == nil || *s.ClientUsedGap != 100 {
		t.Errorf("the gap to the browser's time is 100, got %v", s.ClientUsedGap)
	}
	if s.PasteRatio["1"] != 1 || s.PasteRatio["2"] != 0.5 || s.PasteRatio["3"] != 1 {
		t.Errorf("ratios %v", s.PasteRatio)
	}
	if _, ok := s.PasteRatio["9"]; ok {
		t.Error("a paste in a question that is not in the paper is not a signal")
	}
	// question 1: all pasted and long enough; question 3: all pasted but only 3 characters long, which proves nothing
	if len(s.LargePasteQuestions) != 1 || s.LargePasteQuestions[0] != 1 {
		t.Errorf("large pastes %v, want [1]", s.LargePasteQuestions)
	}
}

func TestExamSignalsWithoutReports(t *testing.T) {
	s := computeExamSignals(ExamPaper{}, nil, nil, 0, 5, nil)
	if s.ClientUsedGap != nil || s.PasteRatio == nil || s.LargePasteQuestions == nil {
		t.Errorf("empty signals must still have their maps and lists (they are stored as JSON): %+v", s)
	}
}

func TestExamPasteRatioIsCappedAtOne(t *testing.T) {
	p := ExamPaper{Questions: []ExamQuestion{{ID: 1, Type: QShort}}}
	in := &examIntegrity{Pastes: []examPaste{{Q: 1, Len: 500}, {Q: 1, Len: 500}}}
	s := computeExamSignals(p, map[string]any{"1": strings.Repeat("x", 150)}, in, 0, 0, nil)
	if s.PasteRatio["1"] != 1 {
		t.Errorf("ratio %v, want 1", s.PasteRatio["1"])
	}
}

func TestExamCountersLimits(t *testing.T) {
	ok := examCounters{SwitchCount: 3, PasteCount: 2, FullscreenExits: 1, Integrity: &examIntegrity{Pastes: []examPaste{{Q: 1, Len: 30}}, SwitchSeconds: 12}}
	got, err := ok.clean()
	if err != nil || got.Integrity == nil || len(got.Integrity.Pastes) != 1 {
		t.Fatalf("a normal report must pass: %v %+v", err, got)
	}
	if got, err := (examCounters{}).clean(); err != nil || got.Integrity == nil {
		t.Fatalf("an empty report is fine and gets an empty integrity object: %v", err)
	}
	for name, c := range map[string]examCounters{
		"negative switches":      {SwitchCount: -1},
		"too many switches":      {SwitchCount: examMaxCounter + 1},
		"too many pastes":        {PasteCount: examMaxCounter + 1},
		"too many exits":         {FullscreenExits: examMaxCounter + 1},
		"too many paste records": {Integrity: &examIntegrity{Pastes: make([]examPaste, examMaxPastes+1)}},
		"a negative paste":       {Integrity: &examIntegrity{Pastes: []examPaste{{Q: 1, Len: -1}}}},
		"a huge paste":           {Integrity: &examIntegrity{Pastes: []examPaste{{Q: 1, Len: examMaxSecondsValue + 1}}}},
		"negative switch time":   {Integrity: &examIntegrity{SwitchSeconds: -1}},
	} {
		if _, err := c.clean(); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	edge := examCounters{SwitchCount: examMaxCounter, Integrity: &examIntegrity{Pastes: make([]examPaste, examMaxPastes)}}
	if _, err := edge.clean(); err != nil {
		t.Errorf("the limits themselves are allowed: %v", err)
	}
}

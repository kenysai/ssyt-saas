package recruit

import (
	"math"
	"strconv"
)

// Integrity signals. What the browser reports (switching away from the page, leaving full screen, pasting a long text)
// is the candidate's own word: the server only checks its format and caps it, and shows it as a signal, never as a
// conclusion. What the server measures itself is the clock: how long the exam took, how late it came, and how much of
// an answer was pasted.

const (
	examMaxCounter       = 10000   // the most a counter may say
	examMaxPastes        = 200     // the most paste records kept
	examMaxSecondsValue  = 1000000 // switch_seconds and time_used_seconds
	examLargePasteRatio  = 0.8
	examLargePasteMinLen = 100 // an answer shorter than this is never called "pasted"
)

// examPaste is one recorded paste: the question and how long the pasted text was.
type examPaste struct {
	Q   int `json:"q"`
	Len int `json:"len"`
}

// examIntegrity is what the browser reports besides the three counters.
type examIntegrity struct {
	Pastes        []examPaste `json:"pastes"`
	SwitchSeconds int         `json:"switch_seconds"`
	// ClientUsed is the time the browser says it took, kept next to the server's own measure.
	ClientUsed *int `json:"client_used,omitempty"`
}

// examCounters are the counters of a save or a submit.
type examCounters struct {
	SwitchCount     int            `json:"switch_count"`
	PasteCount      int            `json:"paste_count"`
	FullscreenExits int            `json:"fullscreen_exits"`
	Integrity       *examIntegrity `json:"integrity"`
}

// clean checks the ranges and returns the integrity object to store (never nil).
func (c examCounters) clean() (examCounters, error) {
	for _, n := range []int{c.SwitchCount, c.PasteCount, c.FullscreenExits} {
		if n < 0 || n > examMaxCounter {
			return c, invalid("counters", "计数超出范围")
		}
	}
	in := c.Integrity
	if in == nil {
		in = &examIntegrity{}
	}
	if len(in.Pastes) > examMaxPastes {
		return c, invalid("counters", "粘贴记录过多")
	}
	for _, p := range in.Pastes {
		if p.Q < 0 || p.Q > 1000 || p.Len < 0 || p.Len > examMaxSecondsValue {
			return c, invalid("counters", "粘贴记录不正确")
		}
	}
	if in.SwitchSeconds < 0 || in.SwitchSeconds > examMaxSecondsValue {
		return c, invalid("counters", "切屏时长超出范围")
	}
	c.Integrity = &examIntegrity{Pastes: append([]examPaste{}, in.Pastes...), SwitchSeconds: in.SwitchSeconds}
	return c, nil
}

// examSignals are the signals the server derives at submission.
type examSignals struct {
	LateSeconds         int                `json:"late_seconds"`
	TimeUsedSeconds     int                `json:"time_used_seconds"`
	ClientUsedGap       *int               `json:"client_used_gap,omitempty"` // the browser's time minus the server's
	PasteRatio          map[string]float64 `json:"paste_ratio"`               // by question id: pasted characters / answer length, at most 1
	LargePasteQuestions []int              `json:"large_paste_questions"`
}

// computeExamSignals derives the signals. clientUsed is what the browser reported (nil = nothing).
func computeExamSignals(p ExamPaper, answers map[string]any, in *examIntegrity, lateSeconds, usedSeconds int, clientUsed *int) examSignals {
	s := examSignals{LateSeconds: lateSeconds, TimeUsedSeconds: usedSeconds,
		PasteRatio: map[string]float64{}, LargePasteQuestions: []int{}}
	if clientUsed != nil {
		gap := *clientUsed - usedSeconds
		s.ClientUsedGap = &gap
	}
	if in == nil {
		return s
	}
	pasted := map[int]int{}
	for _, ps := range in.Pastes {
		pasted[ps.Q] += ps.Len
	}
	for _, q := range p.Questions {
		total := pasted[q.ID]
		if total == 0 {
			continue
		}
		text, _ := answers[strconv.Itoa(q.ID)].(string)
		n := runeLen(text)
		if n == 0 {
			continue
		}
		ratio := math.Min(1, float64(total)/float64(n))
		s.PasteRatio[strconv.Itoa(q.ID)] = math.Round(ratio*100) / 100
		if ratio >= examLargePasteRatio && n >= examLargePasteMinLen {
			s.LargePasteQuestions = append(s.LargePasteQuestions, q.ID)
		}
	}
	return s
}

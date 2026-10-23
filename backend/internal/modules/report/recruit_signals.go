package report

import (
	"math"
	"sort"
)

// Signals are the unusual numbers of a weekly or monthly report, found by code (never by a model): a rate of the
// period that is clearly worse than the same rate over the eight periods before it. They compare event rates
// (interviews held, offers decided, resumes entered), not the funnel: the people entered last week have not had
// the time to go through the funnel, so comparing their conversion with older batches would report "low" every
// week. A signal carries only its code and the numbers; the words are the frontend's.
const (
	SignalInterviewPassLow = "INTERVIEW_PASS_LOW" // passed / (passed + failed) clearly lower than before
	SignalNoShowHigh       = "NO_SHOW_HIGH"       // no-shows / (passed + failed + no-shows) clearly higher
	SignalOfferAcceptLow   = "OFFER_ACCEPT_LOW"   // accepted / (accepted + declined) clearly lower
	SignalIntakeDrop       = "INTAKE_DROP"        // far fewer resumes entered than in a typical earlier period
)

// The thresholds. A rate needs enough people in both windows to say anything; the difference must be both
// statistically clear and big enough to matter.
const (
	signalMinCurrent   = 8    // people in the current period's denominator
	signalMinBaseline  = 30   // people in the baseline's denominator
	signalAlpha        = 0.05 // one-sided p-value
	signalMinDiffPct   = 10.0 // percentage points
	signalBaselinePeri = 8    // earlier periods of the same length the baseline is made of
	intakeMinMean      = 5.0  // a baseline mean under this is too thin to call a drop
	intakeDropFactor   = 0.7  // the period must be under 70% of the mean ...
	intakeDropSigmas   = 2.0  // ... and more than two standard deviations (Poisson: sqrt(mean)) below it
)

// Counts is a rate's numerator and denominator.
type Counts struct{ Num, Den int }

// Signal is what the report returns: the code and the numbers behind it. For a rate, Cur and Base are percentages
// and CurN and BaseN the people counted; for INTAKE_DROP Cur is the period's intake, Base the mean of an earlier
// period, and CurN and BaseN are 0.
type Signal struct {
	Code  string  `json:"code"`
	Cur   float64 `json:"cur"`
	Base  float64 `json:"base"`
	CurN  int     `json:"cur_n"`
	BaseN int     `json:"base_n"`
}

// signalHigh says which way a rate signal points: true when a HIGHER rate is the bad news.
func signalHigh(code string) bool { return code == SignalNoShowHigh }

// normalCDF is the standard normal distribution function.
func normalCDF(z float64) float64 { return 0.5 * math.Erfc(-z/math.Sqrt2) }

// DetectRateSignal compares the current period's rate with the baseline's by a two-proportion z-test, one-sided in
// the direction of the code (a pass rate or an accept rate that is too LOW, a no-show rate that is too HIGH). It
// reports a signal only when the p-value is under 0.05 and the rates differ by at least 10 percentage points, and
// says nothing at all when there are too few people to judge (it does not say "normal" either).
func DetectRateSignal(code string, cur, base Counts) (Signal, bool) {
	if cur.Den < signalMinCurrent || base.Den < signalMinBaseline || cur.Num < 0 || base.Num < 0 || cur.Num > cur.Den || base.Num > base.Den {
		return Signal{}, false
	}
	p1 := float64(cur.Num) / float64(cur.Den)
	p0 := float64(base.Num) / float64(base.Den)
	pooled := float64(cur.Num+base.Num) / float64(cur.Den+base.Den)
	se := math.Sqrt(pooled * (1 - pooled) * (1/float64(cur.Den) + 1/float64(base.Den)))
	if se == 0 { // everybody or nobody on both sides: no difference to speak of
		return Signal{}, false
	}
	z := (p1 - p0) / se
	var p, diff float64
	if signalHigh(code) {
		p, diff = 1-normalCDF(z), p1-p0
	} else {
		p, diff = normalCDF(z), p0-p1
	}
	if p >= signalAlpha || diff*100 < signalMinDiffPct {
		return Signal{}, false
	}
	return Signal{Code: code, Cur: pct1(cur.Num, cur.Den), Base: pct1(base.Num, base.Den), CurN: cur.Den, BaseN: base.Den}, true
}

// DetectIntakeDrop says whether the period's intake is far below an earlier period's: under 70% of the baseline
// mean and more than two Poisson standard deviations below it (baselineTotal is the intake of the eight earlier
// periods together). A baseline mean under 5 is too thin to call.
func DetectIntakeDrop(cur, baselineTotal, periods int) (Signal, bool) {
	if periods <= 0 {
		return Signal{}, false
	}
	mean := float64(baselineTotal) / float64(periods)
	if mean < intakeMinMean {
		return Signal{}, false
	}
	c := float64(cur)
	if c >= mean-intakeDropSigmas*math.Sqrt(mean) || c >= mean*intakeDropFactor {
		return Signal{}, false
	}
	return Signal{Code: SignalIntakeDrop, Cur: c, Base: math.Round(mean*10) / 10}, true
}

// eventCounts are the event figures the signals compare, for one window.
type eventCounts struct {
	Intake        int // resumes entered, the talent pool included
	IvPass        int
	IvFail        int
	IvNoShow      int
	OfferAccepted int
	OfferDeclined int
}

// detectSignals compares a period with its baseline (the eight periods before it). The result is sorted by code.
func detectSignals(cur, base eventCounts) []Signal {
	out := []Signal{}
	add := func(s Signal, ok bool) {
		if ok {
			out = append(out, s)
		}
	}
	add(DetectRateSignal(SignalInterviewPassLow, Counts{cur.IvPass, cur.IvPass + cur.IvFail}, Counts{base.IvPass, base.IvPass + base.IvFail}))
	add(DetectRateSignal(SignalNoShowHigh, Counts{cur.IvNoShow, cur.IvPass + cur.IvFail + cur.IvNoShow}, Counts{base.IvNoShow, base.IvPass + base.IvFail + base.IvNoShow}))
	add(DetectRateSignal(SignalOfferAcceptLow, Counts{cur.OfferAccepted, cur.OfferAccepted + cur.OfferDeclined}, Counts{base.OfferAccepted, base.OfferAccepted + base.OfferDeclined}))
	add(DetectIntakeDrop(cur.Intake, base.Intake, signalBaselinePeri))
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

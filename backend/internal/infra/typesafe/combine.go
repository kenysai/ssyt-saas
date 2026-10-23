package typesafe

import "math"

// Pure helpers for turning answers into decisions in code. Thresholds are the caller's: TypeSafe gives
// probabilities, code decides (see .local/designs/typesafe-opportunities.md 4.0).

// NormalizeScore scales a Score answer (0..levels-1) to 0..1 so scales of different length can be combined.
// levels < 2 gives 0.
func NormalizeScore(score float64, levels int) float64 {
	if levels < 2 {
		return 0
	}
	return math.Min(math.Max(score/float64(levels-1), 0), 1)
}

// RoundLevel rounds a score to the nearest level number, clamped to 0..levels-1 (halves round up).
func RoundLevel(score float64, levels int) int {
	if levels < 1 {
		return 0
	}
	l := int(math.Floor(score + 0.5))
	return min(max(l, 0), levels-1)
}

// NoulConfidence is |2p-1|: 0 at p=0.5, 1 at p=0 or 1 (the docs' "confidence-style number" for a Noul).
func NoulConfidence(p float64) float64 { return math.Abs(2*p - 1) }

// Band is where a Noul probability falls between two thresholds.
type Band int

const (
	BandNo        Band = iota // p <= low
	BandUncertain             // low < p < high
	BandYes                   // p >= high
)

// NoulBand sorts p into yes (p >= high), no (p <= low) or uncertain. Typical starting points are 0.7/0.3; tune
// them on labelled data of our own (cmd/tseval), not on the docs' examples.
func NoulBand(p, low, high float64) Band {
	switch {
	case p >= high:
		return BandYes
	case p <= low:
		return BandNo
	}
	return BandUncertain
}

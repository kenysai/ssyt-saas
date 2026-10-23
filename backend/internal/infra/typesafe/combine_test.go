package typesafe

import (
	"math"
	"testing"
)

func TestNormalizeScore(t *testing.T) {
	for _, tc := range []struct {
		score  float64
		levels int
		want   float64
	}{
		{0, 5, 0}, {2, 5, 0.5}, {4, 5, 1}, {1.7, 3, 0.85}, {3, 4, 1}, {5, 5, 1}, {-1, 5, 0}, {2, 1, 0}, {2, 0, 0},
	} {
		if got := NormalizeScore(tc.score, tc.levels); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("NormalizeScore(%v,%d) = %v, want %v", tc.score, tc.levels, got, tc.want)
		}
	}
}

func TestRoundLevel(t *testing.T) {
	for _, tc := range []struct {
		score  float64
		levels int
		want   int
	}{
		{0, 4, 0}, {0.49, 4, 0}, {0.5, 4, 1}, {1.7, 4, 2}, {2.5, 4, 3}, {2.99, 4, 3}, {3.6, 4, 3}, {-0.4, 4, 0}, {9, 4, 3}, {1, 0, 0},
	} {
		if got := RoundLevel(tc.score, tc.levels); got != tc.want {
			t.Errorf("RoundLevel(%v,%d) = %d, want %d", tc.score, tc.levels, got, tc.want)
		}
	}
}

func TestNoulConfidenceAndBand(t *testing.T) {
	for p, want := range map[float64]float64{0: 1, 0.5: 0, 1: 1, 0.75: 0.5, 0.25: 0.5} {
		if got := NoulConfidence(p); math.Abs(got-want) > 1e-9 {
			t.Errorf("NoulConfidence(%v) = %v, want %v", p, got, want)
		}
	}
	for _, tc := range []struct {
		p    float64
		want Band
	}{
		{0.95, BandYes}, {0.7, BandYes}, {0.69, BandUncertain}, {0.5, BandUncertain}, {0.31, BandUncertain}, {0.3, BandNo}, {0, BandNo},
	} {
		if got := NoulBand(tc.p, 0.3, 0.7); got != tc.want {
			t.Errorf("NoulBand(%v) = %v, want %v", tc.p, got, tc.want)
		}
	}
}

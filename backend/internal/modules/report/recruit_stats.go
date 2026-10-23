package report

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Buckets and summary statistics of the recruitment reports. The bucket names are stable codes the frontend words.

// Salary buckets (K yuan a month).
const (
	SalaryUnder15 = "lt15"
	Salary15to25  = "15_25"
	Salary25to35  = "25_35"
	SalaryOver35  = "gte35"
	SalaryUnset   = "unfilled"
)

var salaryOrder = []string{SalaryUnder15, Salary15to25, Salary25to35, SalaryOver35, SalaryUnset}

var firstNumber = regexp.MustCompile(`\d+(?:\.\d+)?`)

// salaryBucket reads the first number of an expected salary text as K yuan a month: "25-30K" is 25. rims stopped at
// the whole part of it, so "20000-25000" (yuan) was read as 20000K and landed in the top bucket; a first number of
// 1000 or more is yuan here and is divided by 1000, and a text with 万 ("2.5万", "1.5-2万") is in units of ten
// thousand yuan, so a first number under 1000 is multiplied by 10. No number is not filled.
func salaryBucket(text string) string {
	m := firstNumber.FindString(text)
	if m == "" {
		return SalaryUnset
	}
	v, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return SalaryOver35
	}
	if v >= 1000 {
		v /= 1000
	} else if strings.Contains(text, "万") {
		v *= 10
	}
	switch {
	case v < 15:
		return SalaryUnder15
	case v < 25:
		return Salary15to25
	case v < 35:
		return Salary25to35
	}
	return SalaryOver35
}

// Years-of-experience buckets.
const (
	ExpFresh = "fresh" // 应届/未填: none or not filled
	Exp1to2  = "1_2"
	Exp3to4  = "3_4"
	Exp5to7  = "5_7"
	Exp8Plus = "8_plus"
)

var experienceOrder = []string{ExpFresh, Exp1to2, Exp3to4, Exp5to7, Exp8Plus}

// experienceBucket is rims': 0 or not filled is "fresh", then 1-2, 3-4, 5-7 and 8 or more years.
func experienceBucket(years *int) string {
	y := 0
	if years != nil {
		y = *years
	}
	switch {
	case y <= 0:
		return ExpFresh
	case y < 3:
		return Exp1to2
	case y < 5:
		return Exp3to4
	case y < 8:
		return Exp5to7
	}
	return Exp8Plus
}

// DayStats summarises a list of day counts.
type DayStats struct {
	N       int     `json:"n"`
	AvgDays float64 `json:"avg_days"`
	Median  float64 `json:"median_days"`
	P90     float64 `json:"p90_days"`
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// summarize returns the count, mean, median and 90th percentile (linear interpolation between the closest ranks,
// like SQL's percentile_cont) of the values, rounded to one decimal. No values is all zeros with N 0.
func summarize(vals []float64) DayStats {
	if len(vals) == 0 {
		return DayStats{}
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	sum := 0.0
	for _, v := range s {
		sum += v
	}
	return DayStats{N: len(s), AvgDays: round1(sum / float64(len(s))), Median: round1(percentile(s, 0.5)), P90: round1(percentile(s, 0.9))}
}

// percentile of an ascending list.
func percentile(sorted []float64, p float64) float64 {
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return sorted[lo] + (sorted[hi]-sorted[lo])*(pos-float64(lo))
}

package main

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

// Outcome is what TypeSafe said about one row (or why it said nothing).
type Outcome struct {
	Row
	Pred string  // the predicted class
	Conf float64 // confidence of the answer (a Noul's is |2p-1|)
	Raw  float64 // noul: p of yes; score: the expected score; choice: unused
	Err  error
}

// Cost of input tokens in USD per million (docs, models page; output is free). Only for the estimate printed.
const usdPerMillionInput = 0.042

var thresholds = []float64{0, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9}

type Report struct {
	Spec      *Spec
	Models    map[string]bool
	N         int // rows
	Answered  int
	Errors    map[string]int // by error kind
	Correct   int
	Classes   []string
	Matrix    [][]int // [true class][predicted class]
	Within1   int     // score: |pred-label| <= 1
	MAE       float64 // score
	Spearman  float64 // score, NaN when undefined
	Bins      [10]struct{ N, Correct int }
	Table     []ThresholdRow
	NoulTable []NoulRow // noul only: yes decisions by p threshold
	InputTok  int
}

// ThresholdRow is "act on answers with confidence >= T": how many rows that covers and how often they are right.
type ThresholdRow struct {
	T       float64
	Covered int
	Correct int
}

// NoulRow is "say yes when p >= T".
type NoulRow struct {
	T          float64
	TP, FP, FN int
	Precision  float64
	Recall     float64
}

func errKind(err error) string {
	for _, k := range []error{typesafe.ErrNotConfigured, typesafe.ErrTimeout, typesafe.ErrRateLimited, typesafe.ErrOverloaded,
		typesafe.ErrTooLarge, typesafe.ErrBadRequest, typesafe.ErrUnauthorized, typesafe.ErrBadResponse, typesafe.ErrUnavailable} {
		if errorsIs(err, k) {
			return strings.TrimPrefix(k.Error(), "typesafe: ")
		}
	}
	return "other"
}

func analyze(spec *Spec, outs []Outcome, models map[string]bool, inputTokens int) *Report {
	classes := spec.classes()
	idx := map[string]int{}
	for i, c := range classes {
		idx[c] = i
	}
	r := &Report{Spec: spec, Models: models, N: len(outs), Errors: map[string]int{}, Classes: classes, InputTok: inputTokens,
		Spearman: math.NaN(), Matrix: make([][]int, len(classes))}
	for i := range r.Matrix {
		r.Matrix[i] = make([]int, len(classes))
	}
	var labels, scores []float64
	var absErr float64
	var answered []Outcome
	for _, o := range outs {
		if o.Err != nil {
			r.Errors[errKind(o.Err)]++
			continue
		}
		answered = append(answered, o)
	}
	r.Answered = len(answered)
	for _, o := range answered {
		ti, pi := idx[o.Label], idx[o.Pred]
		r.Matrix[ti][pi]++
		ok := o.Pred == o.Label
		if ok {
			r.Correct++
		}
		b := min(int(o.Conf*10), 9)
		r.Bins[b].N++
		if ok {
			r.Bins[b].Correct++
		}
		if spec.Kind == "score" {
			if d := math.Abs(float64(pi - ti)); d <= 1 {
				r.Within1++
			}
			absErr += math.Abs(o.Raw - float64(ti))
			labels = append(labels, float64(ti))
			scores = append(scores, o.Raw)
		}
	}
	if spec.Kind == "score" && r.Answered > 0 {
		r.MAE = absErr / float64(r.Answered)
		r.Spearman = spearman(labels, scores)
	}
	for _, t := range thresholds {
		row := ThresholdRow{T: t}
		for _, o := range answered {
			if o.Conf >= t {
				row.Covered++
				if o.Pred == o.Label {
					row.Correct++
				}
			}
		}
		r.Table = append(r.Table, row)
	}
	if spec.Kind == "noul" {
		for _, t := range []float64{0.3, 0.5, 0.7, 0.9} {
			row := NoulRow{T: t}
			for _, o := range answered {
				yes := o.Raw >= t
				switch {
				case yes && o.Label == "true":
					row.TP++
				case yes && o.Label == "false":
					row.FP++
				case !yes && o.Label == "true":
					row.FN++
				}
			}
			row.Precision, row.Recall = ratio(row.TP, row.TP+row.FP), ratio(row.TP, row.TP+row.FN)
			r.NoulTable = append(r.NoulTable, row)
		}
	}
	return r
}

func ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}

func pct(f float64) string {
	if math.IsNaN(f) {
		return "  n/a"
	}
	return fmt.Sprintf("%5.1f%%", 100*f)
}

// spearman is the rank correlation with ties given their average rank; NaN when either side is constant.
func spearman(x, y []float64) float64 {
	rx, ry := ranks(x), ranks(y)
	n := float64(len(x))
	var mx, my float64
	for i := range rx {
		mx += rx[i]
		my += ry[i]
	}
	mx, my = mx/n, my/n
	var sxy, sxx, syy float64
	for i := range rx {
		sxy += (rx[i] - mx) * (ry[i] - my)
		sxx += (rx[i] - mx) * (rx[i] - mx)
		syy += (ry[i] - my) * (ry[i] - my)
	}
	if sxx == 0 || syy == 0 {
		return math.NaN()
	}
	return sxy / math.Sqrt(sxx*syy)
}

func ranks(v []float64) []float64 {
	idx := make([]int, len(v))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return v[idx[a]] < v[idx[b]] })
	out := make([]float64, len(v))
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && v[idx[j+1]] == v[idx[i]] {
			j++
		}
		avg := float64(i+j)/2 + 1
		for k := i; k <= j; k++ {
			out[idx[k]] = avg
		}
		i = j + 1
	}
	return out
}

// Print writes the report: accuracy, confusion matrix, confidence against accuracy, coverage against precision.
func (r *Report) Print(w io.Writer) {
	var models []string
	for m := range r.Models {
		models = append(models, m)
	}
	sort.Strings(models)
	fmt.Fprintf(w, "== %s (%s) ==\n", r.Spec.Name, r.Spec.Kind)
	fmt.Fprintf(w, "model(s) that answered: %s\n", strings.Join(models, ", "))
	fmt.Fprintf(w, "rows %d, answered %d, failed %d", r.N, r.Answered, r.N-r.Answered)
	if len(r.Errors) > 0 {
		var ks []string
		for k, n := range r.Errors {
			ks = append(ks, fmt.Sprintf("%s x%d", k, n))
		}
		sort.Strings(ks)
		fmt.Fprintf(w, " (%s)", strings.Join(ks, ", "))
	}
	fmt.Fprintf(w, "\ninput tokens %d, about $%.5f at $%.3f per million\n\n", r.InputTok, float64(r.InputTok)*usdPerMillionInput/1e6, usdPerMillionInput)
	if r.Answered == 0 {
		fmt.Fprintln(w, "nothing was answered: no statistics")
		return
	}
	fmt.Fprintf(w, "accuracy: %s (%d of %d)\n", pct(float64(r.Correct)/float64(r.Answered)), r.Correct, r.Answered)
	if r.Spec.Kind == "score" {
		fmt.Fprintf(w, "within one level: %s   mean absolute error: %.2f levels   Spearman: %s\n",
			pct(float64(r.Within1)/float64(r.Answered)), r.MAE, spearmanText(r.Spearman))
	}

	fmt.Fprintf(w, "\nconfusion matrix (rows: human label, columns: TypeSafe)\n")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprint(tw, "\t")
	for _, c := range r.Classes {
		fmt.Fprintf(tw, "%s\t", c)
	}
	fmt.Fprintln(tw)
	for i, c := range r.Classes {
		fmt.Fprintf(tw, "%s\t", c)
		for j := range r.Classes {
			fmt.Fprintf(tw, "%d\t", r.Matrix[i][j])
		}
		fmt.Fprintln(tw)
	}
	tw.Flush()

	fmt.Fprintf(w, "\nconfidence against accuracy\n")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "confidence\trows\taccuracy")
	for i, b := range r.Bins {
		if b.N == 0 {
			continue
		}
		fmt.Fprintf(tw, "%.1f-%.1f\t%d\t%s\n", float64(i)/10, float64(i+1)/10, b.N, pct(float64(b.Correct)/float64(b.N)))
	}
	tw.Flush()

	fmt.Fprintf(w, "\nthresholds: act on an answer only when its confidence is at least T\n")
	tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "T\tcoverage\tprecision\trows")
	for _, row := range r.Table {
		prec := math.NaN()
		if row.Covered > 0 {
			prec = float64(row.Correct) / float64(row.Covered)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\n", strconv.FormatFloat(row.T, 'f', 1, 64), pct(float64(row.Covered)/float64(r.Answered)), pct(prec), row.Covered)
	}
	tw.Flush()

	if len(r.NoulTable) > 0 {
		fmt.Fprintf(w, "\nsay yes when p >= T (positive class = true)\n")
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "T\tprecision\trecall\tTP\tFP\tFN")
		for _, row := range r.NoulTable {
			fmt.Fprintf(tw, "%.1f\t%s\t%s\t%d\t%d\t%d\n", row.T, pct(row.Precision), pct(row.Recall), row.TP, row.FP, row.FN)
		}
		tw.Flush()
	}
	fmt.Fprintln(w, "\nA small sample gives thresholds that look better than they are; confidence is how concentrated the answer is, not a rate of being right.")
}

func spearmanText(f float64) string {
	if math.IsNaN(f) {
		return "n/a (a constant side)"
	}
	return fmt.Sprintf("%.3f", f)
}

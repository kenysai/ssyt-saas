package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dgt-saas/backend/internal/infra/typesafe"
)

// Spec says which question to ask about every row of the data. One spec = one TypeSafe question, so that the
// result is one confusion matrix; evaluate a design with several questions with one spec per question.
type Spec struct {
	Name         string   `json:"name"`
	Kind         string   `json:"kind"` // noul | choice | score
	Instructions any      `json:"instructions"`
	Options      []Option `json:"options"` // choice, in the order asked (the model leans to the first)
	Levels       []any    `json:"levels"`  // score, lowest first
	TrueMeans    any      `json:"true_means"`
	FalseMeans   any      `json:"false_means"`
	// Model pins the model (e.g. jev-1.13.0); empty = TYPESAFE_MODEL or jev-latest. Compare models by running twice.
	Model string `json:"model"`
}

type Option struct {
	Name        string `json:"name"`
	Description any    `json:"description"`
}

// Row is one labelled example: State is what the question is asked about, Label the human answer.
type Row struct {
	ID    string
	State any
	Label string
}

// underLocal reports whether path lies inside a ".local" directory: labelled data holds real names and
// resumes, and .local/ is the one place that is never committed.
func underLocal(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(abs)), "/") {
		if part == ".local" {
			return true
		}
	}
	return false
}

func loadSpec(path string) (*Spec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Spec
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.Name == "" {
		s.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if _, err := s.question(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &s, nil
}

// question builds the typesafe question; it is also the spec's validation.
func (s *Spec) question() (typesafe.Q, error) {
	const id = "q"
	var q typesafe.Q
	switch s.Kind {
	case "noul":
		q = typesafe.NewNoul(id, s.Instructions)
		if s.TrueMeans != nil || s.FalseMeans != nil {
			q = q.WithCriteria(s.TrueMeans, s.FalseMeans)
		}
	case "choice":
		opts := make([]typesafe.Option, len(s.Options))
		for i, o := range s.Options {
			opts[i] = typesafe.Option{Name: o.Name, Description: o.Description}
		}
		q = typesafe.NewChoice(id, s.Instructions, opts...)
	case "score":
		q = typesafe.NewScore(id, s.Instructions, s.Levels...)
	default:
		return typesafe.Q{}, fmt.Errorf("kind must be noul, choice or score, got %q", s.Kind)
	}
	if s.Instructions == nil {
		return typesafe.Q{}, fmt.Errorf("instructions are missing")
	}
	if err := typesafe.Validate(q); err != nil {
		return typesafe.Q{}, err
	}
	return q, nil
}

// classes are the labels a row may have, in display order.
func (s *Spec) classes() []string {
	switch s.Kind {
	case "choice":
		out := make([]string, len(s.Options))
		for i, o := range s.Options {
			out[i] = o.Name
		}
		return out
	case "score":
		out := make([]string, len(s.Levels))
		for i := range out {
			out[i] = strconv.Itoa(i)
		}
		return out
	}
	return []string{"true", "false"}
}

// normLabel maps a label as a human wrote it to a class, or "" when it is not one.
func (s *Spec) normLabel(raw string) string {
	raw = strings.TrimSpace(raw)
	if s.Kind == "noul" {
		switch strings.ToLower(raw) {
		case "true", "yes", "y", "1", "是":
			return "true"
		case "false", "no", "n", "0", "否":
			return "false"
		}
		return ""
	}
	for _, c := range s.classes() {
		if c == raw {
			return c
		}
	}
	return ""
}

// loadRows reads a JSON array of {"id","state","label"} or a CSV whose header has id and label; the state is the
// "state" column, or, without one, an object of every other column (named fields, e.g. a_name / b_name).
func loadRows(path string, s *Spec) ([]Row, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []Row
	if strings.EqualFold(filepath.Ext(path), ".json") {
		var in []struct {
			ID    any `json:"id"`
			State any `json:"state"`
			Label any `json:"label"`
		}
		if err := json.Unmarshal(b, &in); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for i, r := range in {
			rows = append(rows, Row{ID: idText(r.ID, i+1), State: r.State, Label: fmt.Sprint(r.Label)})
		}
	} else {
		recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff"))).ReadAll()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(recs) < 2 {
			return nil, fmt.Errorf("%s: no rows", path)
		}
		col := map[string]int{}
		for i, h := range recs[0] {
			col[strings.TrimSpace(h)] = i
		}
		li, ok := col["label"]
		if !ok {
			return nil, fmt.Errorf("%s: the header needs a label column", path)
		}
		for n, rec := range recs[1:] {
			if len(rec) != len(recs[0]) {
				return nil, fmt.Errorf("%s: row %d has %d fields, want %d", path, n+2, len(rec), len(recs[0]))
			}
			id := strconv.Itoa(n + 1)
			if i, ok := col["id"]; ok && rec[i] != "" {
				id = rec[i]
			}
			var state any
			if si, ok := col["state"]; ok {
				state = parseMaybeJSON(rec[si])
			} else {
				obj := map[string]any{}
				for h, i := range col {
					if h != "id" && h != "label" {
						obj[h] = rec[i]
					}
				}
				state = obj
			}
			rows = append(rows, Row{ID: id, State: state, Label: rec[li]})
		}
	}
	for i := range rows {
		norm := s.normLabel(rows[i].Label)
		if norm == "" {
			return nil, fmt.Errorf("row %s: label %q is not one of %v", rows[i].ID, rows[i].Label, s.classes())
		}
		rows[i].Label = norm
		if rows[i].State == nil || rows[i].State == "" {
			return nil, fmt.Errorf("row %s has no state", rows[i].ID)
		}
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("%s: no rows", path)
	}
	return rows, nil
}

func idText(v any, n int) string {
	switch x := v.(type) {
	case nil:
		return strconv.Itoa(n)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func parseMaybeJSON(s string) any {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
		var v any
		if json.Unmarshal([]byte(t), &v) == nil {
			return v
		}
	}
	return s
}

// maskState applies typesafe.Mask to every string of a state.
func maskState(v any) any {
	switch x := v.(type) {
	case string:
		return typesafe.Mask(x)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = maskState(x[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = maskState(e)
		}
		return out
	}
	return v
}

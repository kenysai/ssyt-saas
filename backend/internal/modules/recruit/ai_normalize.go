package recruit

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What the AI steps return is untrusted text turned into JSON: it is cleaned into these shapes before anything is
// stored. The rules are rims' (ai_service.py _normalize_*), with the two differences the port decided on: a score
// the model did not give is a failure, never a made-up 60 (no _normalize_score defaults), and every text is cut
// to what its column or screen can hold.

// Basics are the fields the cleaning master reads off a resume.
type Basics struct {
	Name              string `json:"name"`
	Phone             string `json:"phone"`
	Email             string `json:"email"`
	BaseCity          string `json:"base_city"`
	YearsOfExperience int    `json:"years_of_experience"`
	Age               int    `json:"age"`
	ExpectedSalary    string `json:"expected_salary"`
	Source            string `json:"source"`
}

// EducationEntry is one school of the education history.
type EducationEntry struct {
	School string `json:"school"`
	Major  string `json:"major"`
	Degree string `json:"degree"`
	Period string `json:"period"`
	Type   string `json:"type"`
}

// Education is the structured education (candidates.education); the degree fields are one of 大专/本科/硕士/博士
// or "", so a hard qualification check never reads a made-up value.
type Education struct {
	HighestDegree  string           `json:"highest_degree"`
	FulltimeDegree string           `json:"fulltime_degree"`
	BachelorPath   string           `json:"bachelor_path"`
	History        []EducationEntry `json:"history"`
	Raw            string           `json:"raw"`
}

// WorkItem is one job of the work experience.
type WorkItem struct {
	Company string `json:"company"`
	Period  string `json:"period"`
	Title   string `json:"title"`
	Duties  string `json:"duties"`
}

// ProjectItem is one project of the project experience.
type ProjectItem struct {
	Name             string   `json:"name"`
	Period           string   `json:"period"`
	Description      string   `json:"description"`
	Responsibilities string   `json:"responsibilities"`
	TechStack        []string `json:"tech_stack"`
}

// Structure is a candidate's work and project experience.
type Structure struct {
	Work     []WorkItem    `json:"work_experience"`
	Projects []ProjectItem `json:"project_experience"`
}

// Empty reports whether nothing was found (the "empty skeleton" the parser retries on).
func (s Structure) Empty() bool { return len(s.Work) == 0 && len(s.Projects) == 0 }

// Dimensions are the three sub-scores of a match; a nil one was not given (shown as "—", never invented).
type Dimensions struct {
	TechMatch       *int `json:"tech_match"`
	BackgroundMatch *int `json:"background_match"`
	StabilityMatch  *int `json:"stability_match"`
}

// Score is the match of a candidate with a vacancy (candidates.ai_parsed_info).
type Score struct {
	TotalScore           int        `json:"total_score"`
	Dimensions           Dimensions `json:"dimensions"`
	CoreAdvantages       []string   `json:"core_advantages"`
	RiskWarnings         []string   `json:"risk_warnings"`
	InterviewSuggestions string     `json:"interview_suggestions"`
}

// MandatoryItem is one must-have of the job description and whether the resume meets it.
type MandatoryItem struct {
	Requirement string `json:"requirement"`
	Met         bool   `json:"met"`
	Evidence    string `json:"evidence"`
}

// Mandatory is the verdict on the must-haves (candidates.ai_mandatory_check); without items it passes.
type Mandatory struct {
	Passed  bool            `json:"passed"`
	Items   []MandatoryItem `json:"items"`
	Summary string          `json:"summary"`
}

// Skill is one skill the resume shows, with the level the evidence supports.
type Skill struct {
	Skill string `json:"skill"`
	Level string `json:"level"`
}

// Analysis is what the analysis master produces: the verdict on the must-haves, the score and the skills. The
// shape is the contract between an Analyzer and the code that stores it.
type Analysis struct {
	Mandatory Mandatory `json:"mandatory"`
	Score     Score     `json:"score"`
	Skills    []Skill   `json:"skills"`
}

// ---------------------------------------------------------------- reading loose JSON

func cut(s string, max int) string { return truncateRunes(strings.TrimSpace(s), max) }

// jsonText reads a value as text: a string trimmed, a number as written; anything else is "".
func jsonText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

var leadingNumber = regexp.MustCompile(`^\s*-?\d+(?:\.\d+)?`)

// jsonNumber reads a number the model may have written as a string ("5", "78分" is not one).
func jsonNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0, false
		}
		return t, true
	case string:
		s := strings.TrimSpace(t)
		if m := leadingNumber.FindString(s); m != "" && strings.TrimSpace(strings.TrimPrefix(s, m)) == "" {
			f, err := strconv.ParseFloat(strings.TrimSpace(m), 64)
			return f, err == nil
		}
	}
	return 0, false
}

// jsonInt reads a whole number in [0, max]; anything else (missing, negative, absurd) is 0 = unknown.
func jsonInt(v any, max int) int {
	f, ok := jsonNumber(v)
	if !ok || f < 0 || f > float64(max) {
		return 0
	}
	return int(math.Round(f))
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// ---------------------------------------------------------------- the cleaning master

const (
	maxNameRunes   = maxNameLen // candidates.name VARCHAR(64)
	maxExperiences = 30
	maxExpText     = 4000
)

// normalizeBasics cleans the basics of the cleaning master (rims _normalize_basics); texts are cut to their
// columns, the age and the years of experience are plausible numbers or 0.
func normalizeBasics(v any) Basics {
	m := asMap(v)
	return Basics{
		Name:              cut(jsonText(m["name"]), maxNameRunes),
		Phone:             cut(jsonText(m["phone"]), 32),
		Email:             cut(jsonText(m["email"]), maxEmailLen),
		BaseCity:          cut(jsonText(m["base_city"]), maxCityLen),
		YearsOfExperience: jsonInt(m["years_of_experience"], 60),
		Age:               jsonInt(m["age"], 100),
		ExpectedSalary:    cut(jsonText(m["expected_salary"]), maxExpectedSalaryLen),
		Source:            cut(jsonText(m["source"]), maxSourceLen),
	}
}

var (
	eduLevels     = map[string]bool{"大专": true, "本科": true, "硕士": true, "博士": true}
	bachelorPaths = map[string]bool{"统招": true, "专升本": true, "非全日制": true}
)

// normalizeEducation cleans the structured education (rims _normalize_education): a value outside the allowed
// words becomes "" so the hard-qualification check is never polluted.
func normalizeEducation(v any) Education {
	m := asMap(v)
	level := func(x any) string {
		s := jsonText(x)
		if eduLevels[s] {
			return s
		}
		return ""
	}
	edu := Education{
		HighestDegree:  level(m["highest_degree"]),
		FulltimeDegree: level(m["fulltime_degree"]),
		History:        []EducationEntry{},
		Raw:            cut(jsonText(m["raw"]), 300),
	}
	if p := jsonText(m["bachelor_path"]); bachelorPaths[p] {
		edu.BachelorPath = p
	}
	for _, it := range asList(m["history"]) {
		h := asMap(it)
		if h == nil {
			continue
		}
		school, major := jsonText(h["school"]), jsonText(h["major"])
		if school == "" && major == "" {
			continue
		}
		edu.History = append(edu.History, EducationEntry{
			School: cut(school, 80), Major: cut(major, 80), Degree: cut(jsonText(h["degree"]), 16),
			Period: cut(jsonText(h["period"]), 40), Type: cut(jsonText(h["type"]), 20),
		})
		if len(edu.History) == 10 {
			break
		}
	}
	return edu
}

var techSplit = regexp.MustCompile(`[、,，;；/\s]+`)

// normalizeStructure cleans work and project experience (rims _normalize_parse): objects only, texts trimmed,
// the tech stack a list (a string is split on the usual separators), at most 20 technologies per project.
func normalizeStructure(work, projects any) Structure {
	out := Structure{Work: []WorkItem{}, Projects: []ProjectItem{}}
	for _, it := range asList(work) {
		w := asMap(it)
		if w == nil {
			continue
		}
		out.Work = append(out.Work, WorkItem{
			Company: cut(jsonText(w["company"]), 200), Period: cut(jsonText(w["period"]), 64),
			Title: cut(jsonText(w["title"]), 200), Duties: cut(jsonText(w["duties"]), maxExpText),
		})
		if len(out.Work) == maxExperiences {
			break
		}
	}
	for _, it := range asList(projects) {
		p := asMap(it)
		if p == nil {
			continue
		}
		var tech []string
		switch ts := p["tech_stack"].(type) {
		case string:
			for _, t := range techSplit.Split(ts, -1) {
				tech = append(tech, t)
			}
		case []any:
			for _, t := range ts {
				tech = append(tech, jsonText(t))
			}
		}
		stack := []string{}
		for _, t := range tech {
			if t = cut(t, 60); t != "" {
				stack = append(stack, t)
			}
			if len(stack) == 20 {
				break
			}
		}
		out.Projects = append(out.Projects, ProjectItem{
			Name: cut(jsonText(p["name"]), 200), Period: cut(jsonText(p["period"]), 64),
			Description: cut(jsonText(p["description"]), maxExpText), Responsibilities: cut(jsonText(p["responsibilities"]), maxExpText),
			TechStack: stack,
		})
		if len(out.Projects) == maxExperiences {
			break
		}
	}
	return out
}

// ---------------------------------------------------------------- the analysis master

var skillLevels = map[string]bool{"了解": true, "会": true, "掌握": true, "熟悉": true, "精通": true}

// normalizeSkills keeps {skill, level} pairs whose level is one of the allowed words, drops repeats of a name
// (case-insensitive), at most 40 (rims _normalize_skills).
func normalizeSkills(v any) []Skill {
	out := []Skill{}
	seen := map[string]bool{}
	for _, it := range asList(v) {
		s := asMap(it)
		if s == nil {
			continue
		}
		name, level := jsonText(s["skill"]), jsonText(s["level"])
		if name == "" || !skillLevels[level] {
			continue
		}
		if key := strings.ToLower(name); !seen[key] {
			seen[key] = true
			out = append(out, Skill{Skill: cut(name, 40), Level: level})
		}
		if len(out) == 40 {
			break
		}
	}
	return out
}

// coerceBool reads the booleans a model writes as words (rims _coerce_bool).
func coerceBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case nil:
		return false
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "1", "yes", "y", "是":
			return true
		case "false", "0", "no", "n", "否", "":
			return false
		}
		return true
	}
	return true
}

// normalizeMandatory cleans the verdict on the must-haves (rims _normalize_mandatory): at most 20 items, the
// requirement up to 120 characters, the evidence 200, the summary 200; a verdict without items passes, and one
// with items passes only when every item is met.
func normalizeMandatory(v any) Mandatory {
	m := asMap(v)
	out := Mandatory{Passed: true, Items: []MandatoryItem{}}
	if m == nil {
		return out
	}
	for _, it := range asList(m["items"]) {
		item := asMap(it)
		if item == nil {
			continue
		}
		req := jsonText(item["requirement"])
		if req == "" {
			continue
		}
		out.Items = append(out.Items, MandatoryItem{Requirement: cut(req, 120), Met: coerceBool(item["met"]), Evidence: cut(jsonText(item["evidence"]), 200)})
		if len(out.Items) == 20 {
			break
		}
	}
	// The verdict is what the items say (the prompt's rule: passed only when every item is met), not what the model
	// wrote next to them: a "passed" beside an unmet item would show two answers at once.
	out.Passed = true
	for _, it := range out.Items {
		out.Passed = out.Passed && it.Met
	}
	out.Summary = cut(jsonText(m["summary"]), 200)
	return out
}

// score0to100 rounds to a whole number and clamps to 0..100.
func score0to100(f float64) int {
	return int(math.Max(0, math.Min(100, math.Round(f))))
}

func dimension(v any) *int {
	f, ok := jsonNumber(v)
	if !ok {
		return nil
	}
	n := score0to100(f)
	return &n
}

// textList reads a list of non-empty texts; a single string counts as one entry.
func textList(v any, maxItems, maxRunes int) []string {
	out := []string{}
	add := func(s string) {
		if s = cut(s, maxRunes); s != "" && len(out) < maxItems {
			out = append(out, s)
		}
	}
	switch t := v.(type) {
	case []any:
		for _, it := range t {
			add(jsonText(it))
		}
	case string:
		add(t)
	}
	return out
}

// normalizeScore cleans the score. ok is false when the model gave no usable total_score: the caller treats the
// whole analysis as failed instead of storing a made-up one. The sub-scores it did not give stay nil.
func normalizeScore(v any) (Score, bool) {
	m := asMap(v)
	total, ok := jsonNumber(m["total_score"])
	if !ok {
		return Score{}, false
	}
	sc := Score{TotalScore: score0to100(total), CoreAdvantages: textList(m["core_advantages"], 10, 300), RiskWarnings: textList(m["risk_warnings"], 10, 300)}
	if d := asMap(m["dimensions"]); d != nil {
		sc.Dimensions = Dimensions{TechMatch: dimension(d["tech_match"]), BackgroundMatch: dimension(d["background_match"]), StabilityMatch: dimension(d["stability_match"])}
	}
	switch s := m["interview_suggestions"].(type) {
	case string:
		sc.InterviewSuggestions = cut(s, 3000)
	case []any:
		var lines []string
		for _, it := range s {
			if line := jsonText(it); line != "" {
				lines = append(lines, line)
			}
		}
		sc.InterviewSuggestions = cut(strings.Join(lines, "\n"), 3000)
	}
	return sc, true
}

// isEmptyAnalysis is rims' _is_empty_analyze_master: no score, no must-have items and no skills means the
// model returned a skeleton instead of reading the resume.
func isEmptyAnalysis(data map[string]any) bool {
	if len(data) == 0 {
		return true
	}
	if score := asMap(data["score"]); score != nil {
		if f, ok := jsonNumber(score["total_score"]); ok && f > 0 {
			return false
		}
	}
	if m := asMap(data["mandatory"]); m != nil && len(asList(m["items"])) > 0 {
		return false
	}
	return len(asList(data["skills"])) == 0
}

// parseAnalysis turns a model reply into an Analysis. empty is true for the skeleton (retry), ok false when the
// reply is not usable (no total_score).
func parseAnalysis(data map[string]any) (a *Analysis, empty bool) {
	if isEmptyAnalysis(data) {
		return nil, true
	}
	score, ok := normalizeScore(data["score"])
	if !ok {
		return nil, true
	}
	return &Analysis{Mandatory: normalizeMandatory(data["mandatory"]), Score: score, Skills: normalizeSkills(data["skills"])}, false
}

// textRunes is the length of a text in characters (the unit of every limit here).
func textRunes(s string) int { return utf8.RuneCountInString(s) }

// mustJSON marshals a value that cannot fail to marshal (plain structs and slices of them).
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

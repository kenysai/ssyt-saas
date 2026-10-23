package typesafe

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// Usage is the token usage the API reports for one request (output tokens are not billed).
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// NoulAnswer answers a Noul question. The API returns only the probability of yes and no confidence.
type NoulAnswer struct {
	P float64 // probability of yes, 0..1; near 0.5 means the model is unsure
}

// Confidence is the distance of P from 0.5 on a 0..1 scale (docs: "confidence" page), so that a Noul can be
// gated with the same code as a Choice.
func (a NoulAnswer) Confidence() float64 { return NoulConfidence(a.P) }

// ChoiceAnswer answers a Choice question.
type ChoiceAnswer struct {
	Choice        string             // the option with the highest probability
	Confidence    float64            // 0..1, how concentrated the distribution is; not a rate of being right
	Probabilities map[string]float64 // by option name; an option the API left out is absent (0)
}

// Prob is the probability of the option name (0 when absent).
func (a ChoiceAnswer) Prob(name string) float64 { return a.Probabilities[name] }

// ScoreAnswer answers a Score question.
type ScoreAnswer struct {
	Score         float64   // probability-weighted level, 0..levels-1, may lie between two levels
	Confidence    float64   // 0..1
	Probabilities []float64 // by level number; len == number of levels asked
}

// Levels is the number of levels the question had.
func (a ScoreAnswer) Levels() int { return len(a.Probabilities) }

// Level is Score rounded to the nearest level.
func (a ScoreAnswer) Level() int { return RoundLevel(a.Score, a.Levels()) }

// Normalized is Score scaled to 0..1 (0 = lowest level, 1 = highest), so scores of scales of different length
// can be combined.
func (a ScoreAnswer) Normalized() float64 { return NormalizeScore(a.Score, a.Levels()) }

// Response is a successful System One answer. Every question asked has an answer of the right type in it
// (otherwise Ask returns ErrBadResponse), so the accessors only fail for an id that was not asked.
type Response struct {
	// Model is the model that actually answered ("model" of the response: an alias like jev-latest moves, so store
	// this with any judgement you keep).
	Model    string
	Usage    Usage
	Attempts int // requests it took (1 = no retry)

	noul   map[string]NoulAnswer
	choice map[string]ChoiceAnswer
	score  map[string]ScoreAnswer
}

func (r *Response) Noul(id string) (NoulAnswer, bool)     { a, ok := r.noul[id]; return a, ok }
func (r *Response) Choice(id string) (ChoiceAnswer, bool) { a, ok := r.choice[id]; return a, ok }
func (r *Response) Score(id string) (ScoreAnswer, bool)   { a, ok := r.score[id]; return a, ok }

type wireAnswer struct {
	Type          string             `json:"type"`
	Noul          *float64           `json:"noul"`
	Choice        *string            `json:"choice"`
	Score         *float64           `json:"score"`
	Confidence    *float64           `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

type wireResponse struct {
	Model   string                `json:"model"`
	Answers map[string]wireAnswer `json:"answers"`
	Usage   Usage                 `json:"usage"`
}

func okProb(p float64) bool { return !math.IsNaN(p) && !math.IsInf(p, 0) && p >= 0 && p <= 1 }

// parseResponse decodes a 200 body and checks it against the questions asked.
func parseResponse(body []byte, qs []Q) (*Response, error) {
	var w wireResponse
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("body is not the expected JSON")
	}
	r := &Response{Model: w.Model, Usage: w.Usage,
		noul: map[string]NoulAnswer{}, choice: map[string]ChoiceAnswer{}, score: map[string]ScoreAnswer{}}
	for _, q := range qs {
		a, ok := w.Answers[q.ID]
		if !ok {
			return nil, fmt.Errorf("no answer for question %q", q.ID)
		}
		if a.Type != string(q.Type) {
			return nil, fmt.Errorf("answer of question %q has type %q, want %q", q.ID, a.Type, q.Type)
		}
		switch q.Type {
		case TypeNoul:
			if a.Noul == nil || !okProb(*a.Noul) {
				return nil, fmt.Errorf("answer of question %q has no valid noul probability", q.ID)
			}
			r.noul[q.ID] = NoulAnswer{P: *a.Noul}
		case TypeChoice:
			ans, err := parseChoice(q, a)
			if err != nil {
				return nil, err
			}
			r.choice[q.ID] = ans
		case TypeScore:
			ans, err := parseScore(q, a)
			if err != nil {
				return nil, err
			}
			r.score[q.ID] = ans
		}
	}
	return r, nil
}

func parseChoice(q Q, a wireAnswer) (ChoiceAnswer, error) {
	if a.Choice == nil || a.Confidence == nil || !okProb(*a.Confidence) {
		return ChoiceAnswer{}, fmt.Errorf("answer of question %q lacks a choice or a valid confidence", q.ID)
	}
	offered := map[string]bool{}
	for _, o := range q.Options {
		offered[o.Name] = true
	}
	if !offered[*a.Choice] {
		return ChoiceAnswer{}, fmt.Errorf("answer of question %q picks an option that was not offered", q.ID)
	}
	for name, p := range a.Probabilities {
		if !offered[name] || !okProb(p) {
			return ChoiceAnswer{}, fmt.Errorf("answer of question %q has an unknown option or invalid probability", q.ID)
		}
	}
	probs := make(map[string]float64, len(a.Probabilities))
	for k, v := range a.Probabilities {
		probs[k] = v
	}
	return ChoiceAnswer{Choice: *a.Choice, Confidence: *a.Confidence, Probabilities: probs}, nil
}

func parseScore(q Q, a wireAnswer) (ScoreAnswer, error) {
	n := len(q.Levels)
	if a.Score == nil || a.Confidence == nil || !okProb(*a.Confidence) ||
		math.IsNaN(*a.Score) || *a.Score < -1e-6 || *a.Score > float64(n-1)+1e-6 {
		return ScoreAnswer{}, fmt.Errorf("answer of question %q lacks a score within its levels or a valid confidence", q.ID)
	}
	probs := make([]float64, n)
	for k, p := range a.Probabilities {
		i, err := strconv.Atoi(k)
		if err != nil || i < 0 || i >= n || !okProb(p) {
			return ScoreAnswer{}, fmt.Errorf("answer of question %q has a probability for an unknown level or an invalid one", q.ID)
		}
		probs[i] = p
	}
	return ScoreAnswer{Score: math.Min(math.Max(*a.Score, 0), float64(n-1)), Confidence: *a.Confidence, Probabilities: probs}, nil
}

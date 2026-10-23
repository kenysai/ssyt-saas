package typesafe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// QuestionType is the System One primitive a question uses.
type QuestionType string

const (
	TypeNoul   QuestionType = "noul"   // yes/no: the probability of yes
	TypeChoice QuestionType = "choice" // one of a set of options
	TypeScore  QuestionType = "score"  // a position on ordered, described levels
)

const (
	maxScoreLevels   = 10 // API limit (docs: at least 2 are meaningful, the API accepts up to 10)
	minScoreLevels   = 2
	maxChoiceOptions = 255 // API limit
)

// Option is one answer of a Choice question. Description may be a string or any JSON structure; nil means "the
// name alone is the description".
type Option struct {
	Name        string
	Description any
}

// Q is one question about the state of a request. Build it with NewNoul, NewChoice or NewScore: the order of
// Options and Levels is part of the question (Jev leans to the first option, and a Score level's number is its
// position), so it is kept exactly as given and sent in that order.
type Q struct {
	ID           string // the caller's name for the answer; never sent to the model, unique per request
	Type         QuestionType
	Instructions any // a string, or any JSON structure
	Options      []Option
	Levels       []any
	// TrueMeans / FalseMeans are the optional Noul criteria ("what a yes / a no means").
	TrueMeans, FalseMeans any
}

// NewNoul asks a yes/no question; the answer is the probability of yes.
func NewNoul(id string, instructions any) Q {
	return Q{ID: id, Type: TypeNoul, Instructions: instructions}
}

// WithCriteria adds the Noul criteria that say what a yes and a no mean, for questions whose boundary is subtle.
func (q Q) WithCriteria(trueMeans, falseMeans any) Q {
	q.TrueMeans, q.FalseMeans = trueMeans, falseMeans
	return q
}

// NewChoice asks for one of options (1-255, in the order given; put "cannot tell" in them too).
func NewChoice(id string, instructions any, options ...Option) Q {
	return Q{ID: id, Type: TypeChoice, Instructions: instructions, Options: options}
}

// NewScore rates the state on levels (2-10, lowest first; level i has the number i). Describe every level as a
// concrete situation, not an abstract label.
func NewScore(id string, instructions any, levels ...any) Q {
	return Q{ID: id, Type: TypeScore, Instructions: instructions, Levels: levels}
}

func (q Q) validate() error {
	if q.ID == "" {
		return fmt.Errorf("question without an id")
	}
	if q.Instructions == nil {
		return fmt.Errorf("question %q has no instructions", q.ID)
	}
	if s, ok := q.Instructions.(string); ok && s == "" {
		return fmt.Errorf("question %q has empty instructions", q.ID)
	}
	switch q.Type {
	case TypeNoul:
		if (q.TrueMeans == nil) != (q.FalseMeans == nil) {
			return fmt.Errorf("question %q: set both noul criteria or neither", q.ID)
		}
	case TypeChoice:
		if n := len(q.Options); n < 1 || n > maxChoiceOptions {
			return fmt.Errorf("question %q has %d options, want 1-%d", q.ID, n, maxChoiceOptions)
		}
		seen := map[string]bool{}
		for _, o := range q.Options {
			if o.Name == "" || seen[o.Name] {
				return fmt.Errorf("question %q has an empty or repeated option name %q", q.ID, o.Name)
			}
			seen[o.Name] = true
		}
	case TypeScore:
		if n := len(q.Levels); n < minScoreLevels || n > maxScoreLevels {
			return fmt.Errorf("question %q has %d levels, want %d-%d", q.ID, n, minScoreLevels, maxScoreLevels)
		}
		for i, l := range q.Levels {
			if l == nil {
				return fmt.Errorf("question %q level %d is empty", q.ID, i)
			}
		}
	default:
		return fmt.Errorf("question %q has unknown type %q", q.ID, q.Type)
	}
	return nil
}

// MarshalJSON writes the wire shape of the question. A Choice's criteria is an object whose key order is the
// option order, which a Go map cannot keep, hence the hand-written encoder.
func (q Q) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(`{"type":`)
	writeJSON(&b, string(q.Type))
	b.WriteString(`,"instructions":`)
	writeJSON(&b, q.Instructions)
	switch q.Type {
	case TypeChoice:
		b.WriteString(`,"criteria":{`)
		for i, o := range q.Options {
			if i > 0 {
				b.WriteByte(',')
			}
			writeJSON(&b, o.Name)
			b.WriteByte(':')
			writeJSON(&b, o.Description)
		}
		b.WriteByte('}')
	case TypeScore:
		b.WriteString(`,"criteria":`)
		writeJSON(&b, q.Levels)
	case TypeNoul:
		if q.TrueMeans != nil {
			b.WriteString(`,"criteria":{"true":`)
			writeJSON(&b, q.TrueMeans)
			b.WriteString(`,"false":`)
			writeJSON(&b, q.FalseMeans)
			b.WriteByte('}')
		}
	}
	b.WriteByte('}')
	if !json.Valid(b.Bytes()) {
		return nil, fmt.Errorf("question %q does not encode as JSON", q.ID)
	}
	return b.Bytes(), nil
}

// writeJSON encodes v without HTML escaping (the state is Chinese text with < and & in it).
func writeJSON(b *bytes.Buffer, v any) {
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		b.WriteString("null") // caught by json.Valid / the caller's marshal error
		return
	}
	b.Truncate(b.Len() - 1) // the newline Encode adds
}

// orderedQuestions encodes the questions as one JSON object, in the order given.
type orderedQuestions []Q

func (qs orderedQuestions) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, q := range qs {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSON(&b, q.ID)
		b.WriteByte(':')
		enc, err := q.MarshalJSON()
		if err != nil {
			return nil, err
		}
		b.Write(enc)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Validate checks questions the way Ask does before sending (ids, level and option counts), without a client.
func Validate(qs ...Q) error { return validateQuestions(qs) }

func validateQuestions(qs []Q) error {
	if len(qs) == 0 {
		return fmt.Errorf("no questions")
	}
	seen := map[string]bool{}
	for _, q := range qs {
		if err := q.validate(); err != nil {
			return err
		}
		if seen[q.ID] {
			return fmt.Errorf("question id %q is used twice", q.ID)
		}
		seen[q.ID] = true
		if !utf8.ValidString(q.ID) {
			return fmt.Errorf("question id %q is not UTF-8", q.ID)
		}
	}
	return nil
}

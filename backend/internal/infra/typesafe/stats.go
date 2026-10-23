package typesafe

import (
	"sort"
	"sync"
)

// TagStats is the running total of the calls one feature (tag) made since the process started.
type TagStats struct {
	Tag          string
	Calls        int // requests sent, retries included
	Succeeded    int // Ask calls that returned answers
	Failed       int // Ask calls that returned an error
	Questions    int // questions in the succeeded calls
	InputTokens  int
	OutputTokens int
}

type usageStats struct {
	mu   sync.Mutex
	byTg map[string]*TagStats
}

func newUsageStats() *usageStats { return &usageStats{byTg: map[string]*TagStats{}} }

func (s *usageStats) get(tag string) *TagStats {
	t := s.byTg[tag]
	if t == nil {
		t = &TagStats{Tag: tag}
		s.byTg[tag] = t
	}
	return t
}

func (s *usageStats) attempts(tag string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.get(tag).Calls += n
}

func (s *usageStats) ok(tag string, questions int, u Usage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.get(tag)
	t.Succeeded++
	t.Questions += questions
	t.InputTokens += u.InputTokens
	t.OutputTokens += u.OutputTokens
}

func (s *usageStats) fail(tag string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.get(tag).Failed++
}

// Stats returns the per-tag totals (sorted by tag), the basis for a future monthly spend limit.
func (c *Client) Stats() []TagStats {
	c.stats.mu.Lock()
	defer c.stats.mu.Unlock()
	out := make([]TagStats, 0, len(c.stats.byTg))
	for _, t := range c.stats.byTg {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out
}

package recruitment

import (
	"strings"
	"testing"
)

func TestFallbackResumeScore(t *testing.T) {
	resume := "5年 Go 后端开发经验，熟悉 Kubernetes 和 PostgreSQL"
	jd := "招聘 Go 后端工程师，要求熟悉 Kubernetes、PostgreSQL、微服务架构"

	score := fallbackResumeScore(resume, jd)

	if score.TotalScore < 40 || score.TotalScore > 98 {
		t.Errorf("TotalScore = %d, want in range [40, 98]", score.TotalScore)
	}
	if score.Dimensions.TechMatch < 40 || score.Dimensions.TechMatch > 98 {
		t.Errorf("Dimensions.TechMatch = %d, want in range [40, 98]", score.Dimensions.TechMatch)
	}
	if len(score.CoreAdvantages) == 0 {
		t.Error("CoreAdvantages should not be empty")
	}
	if len(score.RiskWarnings) == 0 {
		t.Error("RiskWarnings should not be empty")
	}
}

func TestFallbackResumeScoreHigherHitRateScoresHigher(t *testing.T) {
	jd := "招聘 Go 后端工程师，要求熟悉 Kubernetes、PostgreSQL、微服务、gRPC、Redis"
	strongResume := "精通 Go、Kubernetes、PostgreSQL、微服务、gRPC、Redis 全栈开发"
	weakResume := "熟悉前端开发，会一点 HTML 和 CSS"

	// Run several times since the heuristic has randomized jitter; averaging
	// reduces flakiness while still verifying the hit-rate signal dominates.
	var strongTotal, weakTotal int
	const runs = 20
	for i := 0; i < runs; i++ {
		strongTotal += fallbackResumeScore(strongResume, jd).TotalScore
		weakTotal += fallbackResumeScore(weakResume, jd).TotalScore
	}

	if strongTotal <= weakTotal {
		t.Errorf("expected strong resume avg score (%d) > weak resume avg score (%d) over %d runs",
			strongTotal/runs, weakTotal/runs, runs)
	}
}

func TestExtractJSONObject(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain json", `{"a":1}`, `{"a":1}`},
		{"fenced markdown", "```json\n{\"a\":1}\n```", `{"a":1}`},
		{"leading commentary", "Here is the result:\n{\"a\":1}", `{"a":1}`},
		{"no json falls back to input", "no json here", "no json here"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.TrimSpace(extractJSONObject(tt.input))
			if got != tt.want {
				t.Errorf("extractJSONObject(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

//go:build integration

package apitest

import (
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/modules/settlement"
)

// A month older than internal settlement itself is not settled: nothing in it was ever priced, so a close there would
// write a debt nobody owed. The month is refused, and the first month a close may write is the launch month.
func TestSettlementRefusesAMonthBeforeTheLaunch(t *testing.T) {
	launch := settlement.LaunchMonth
	settlement.LaunchMonth = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	defer func() { settlement.LaunchMonth = launch }()

	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "上线前项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")

	// the draft still prices it - what the month would have cost is readable - but says why it cannot be closed
	early := f.month(t, f.finance, "2026-08")
	if early.Status != "draft" || early.CanClose || early.BlockedReason != "before_launch" {
		t.Fatalf("a month before the launch: status=%q can_close=%v blocked=%q, want draft/false/before_launch",
			early.Status, early.CanClose, early.BlockedReason)
	}
	if early.Total != 30000 {
		t.Fatalf("the draft total of 2026-08 = %v, want 30000", early.Total)
	}

	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-08/close", nil),
		409, "SETTLEMENT_BEFORE_LAUNCH", map[string]any{"month": "2026-08", "first": "2026-09"})

	// the refused close wrote nothing, and the launch month itself is closeable
	if got := f.env.QueryInt(t, `SELECT count(*) FROM settlement_periods`); got != 0 {
		t.Fatalf("settlement_periods rows after a refused close = %d, want 0", got)
	}
	september := f.month(t, f.finance, "2026-09")
	if !september.CanClose || september.BlockedReason != "" {
		t.Fatalf("2026-09: can_close=%v blocked=%q, want true/\"\"", september.CanClose, september.BlockedReason)
	}
	f.close(t, "2026-09")
	if got := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines WHERE month = '2026-08-01'`); got != 0 {
		t.Fatalf("lines written for the refused month = %d, want 0", got)
	}
}

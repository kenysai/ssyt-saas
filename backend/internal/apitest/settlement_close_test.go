//go:build integration

package apitest

import (
	"fmt"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// settlementBU and the two row types below mirror the settlement module's answers, field by field, so a wrong tag is
// a failed test and not a quietly empty struct.
type settlementBU struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type settlementLine struct {
	ID           int          `json:"id"`
	Kind         string       `json:"kind"`
	AdjustsMonth string       `json:"adjusts_month"`
	EmployeeID   int          `json:"employee_id"`
	EmployeeName string       `json:"employee_name"`
	ProjectName  string       `json:"project_name"`
	SupplyBU     settlementBU `json:"supply_bu"`
	DemandBU     settlementBU `json:"demand_bu"`
	BaseLevel    string       `json:"base_level"`
	ManMonths    float64      `json:"manmonths"`
	Rate         float64      `json:"rate"`
	Amount       float64      `json:"amount"`
}

type settlementAnomaly struct {
	Month        string  `json:"month"`
	EmployeeName string  `json:"employee_name"`
	ProjectName  string  `json:"project_name"`
	SupplyBUID   int     `json:"supply_bu_id"`
	Reason       string  `json:"reason"`
	ManMonths    float64 `json:"manmonths"`
}

type settlementMonth struct {
	Month         string              `json:"month"`
	Status        string              `json:"status"`
	ClosedBy      string              `json:"closed_by"`
	ClosedByName  string              `json:"closed_by_name"`
	ClosedAt      *string             `json:"closed_at"`
	ClosedThrough string              `json:"closed_through"`
	CanClose      bool                `json:"can_close"`
	BlockedReason string              `json:"blocked_reason"`
	Total         float64             `json:"total"`
	Lines         []settlementLine    `json:"lines"`
	Anomalies     []settlementAnomaly `json:"anomalies"`
}

// closeFixture is two BUs with a team in the first, a client, and the two users the settlement names: finance, which
// closes the months, and a leader of the first BU, who only reads them.
type closeFixture struct {
	env     *testutil.Env
	finance testutil.Identity
	leader  testutil.Identity

	client   int
	buA, buB int
	teamA    int
}

func newCloseFixture(t *testing.T) *closeFixture {
	t.Helper()
	env := testutil.New(t)
	f := &closeFixture{
		env:     env,
		finance: env.CreateUser(t, "u-setl-finance", 0, "finance"), // settlement:view + settlement:manage
		client:  env.Client(t, "结算客户"),
	}
	f.buA = env.Department(t, "T-结算A", 0)
	f.teamA = env.Department(t, "T-结算A组", f.buA)
	f.buB = env.Department(t, "T-结算B", 0)
	// the reach of a BU is read from the department its leader sits in, so the user needs a person behind them
	manager := f.person(t, "王经理", f.teamA, "")
	f.leader = env.CreateUser(t, "u-setl-leader", manager, "bu_leader")
	return f
}

// person hires someone in a department (0 = in none) at a level ("" = none), as the settlement finds them.
func (f *closeFixture) person(t *testing.T, name string, deptID int, level string) int {
	t.Helper()
	var id int
	if deptID > 0 {
		id = f.env.Employee(t, name, deptID)
	} else {
		id = f.env.Employee(t, name)
	}
	if level != "" {
		f.env.Exec(t, `UPDATE employees SET base_level = $1 WHERE id = $2`, level, id)
	}
	return id
}

// projectIn files a project under a department: a BU in the normal case, and something else only to build the legacy
// row a month cannot price.
func (f *closeFixture) projectIn(t *testing.T, deptID int, name string) int {
	t.Helper()
	return f.env.QueryInt(t, `INSERT INTO projects (client_id, name, status, start_date, bu_id)
		VALUES ($1, $2, 'active', '2024-01-01', $3) RETURNING id`, f.client, name, deptID)
}

func (f *closeFixture) price(t *testing.T, level string, monthly float64) {
	t.Helper()
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate(level, monthly, "2026-01-01")), 201)
}

func (f *closeFixture) month(t *testing.T, who testutil.Identity, month string) settlementMonth {
	t.Helper()
	r := f.env.Do(t, who, "GET", "/api/settlement/months/"+month, nil)
	want(t, r, 200)
	var view settlementMonth
	r.Decode(t, &view)
	return view
}

func (f *closeFixture) close(t *testing.T, month string) settlementMonth {
	t.Helper()
	r := f.env.Do(t, f.finance, "POST", "/api/settlement/months/"+month+"/close", nil)
	want(t, r, 200)
	var view settlementMonth
	r.Decode(t, &view)
	return view
}

// The edit screens ask one thing of the settlement: the last month that is closed, so a change dated inside it can say
// it lands in a later month's settlement. It is a label and nothing is priced, so it answers before any rate exists.
func TestSettlementClosedThroughNamesTheLatestClosedMonth(t *testing.T) {
	f := newCloseFixture(t)
	ask := func(who testutil.Identity) (int, string) {
		r := f.env.Do(t, who, "GET", "/api/settlement/closed-through", nil)
		var view struct {
			ClosedThrough string `json:"closed_through"`
		}
		if r.Status == 200 {
			r.Decode(t, &view)
		}
		return r.Status, view.ClosedThrough
	}

	if code, got := ask(f.finance); code != 200 || got != "" {
		t.Fatalf("nothing closed yet: HTTP %d, %q", code, got)
	}

	f.env.Exec(t, `INSERT INTO settlement_periods (month, status) VALUES ('2026-03-01','closed'), ('2026-05-01','closed')`)
	if code, got := ask(f.finance); code != 200 || got != "2026-05" {
		t.Fatalf("HTTP %d, %q", code, got)
	}
	// a BU leader reads the same label: it names a month, not anyone's money
	if code, got := ask(f.leader); code != 200 || got != "2026-05" {
		t.Fatalf("leader: HTTP %d, %q", code, got)
	}
	// and someone without settlement:view cannot read the module at all
	outsider := f.env.CreateUser(t, "u-setl-outsider", 0, "project_manager")
	if code, _ := ask(outsider); code != 403 {
		t.Fatalf("outsider: HTTP %d, want 403", code)
	}
}

// A draft is what the month would charge if it were closed now: the pairs whose person and project sit in different
// BUs, at the price the level has that month. Work a BU does for itself is nobody's debt, and nothing is written
// before the close.
func TestSettlementDraftPricesOnlyCrossBUWork(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	own := f.projectIn(t, f.buA, "本BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")
	li := f.person(t, "李四", f.teamA, "mid")
	f.env.Assignment(t, li, own, 100, "2026-01-01", "")

	got := f.month(t, f.finance, "2026-09")
	if got.Month != "2026-09" || got.Status != "draft" {
		t.Fatalf("%+v", got)
	}
	if got.ClosedThrough != "" || got.ClosedBy != "" || got.ClosedAt != nil {
		t.Fatalf("a draft is not a closed month: %+v", got)
	}
	if !got.CanClose || got.BlockedReason != "" || len(got.Anomalies) != 0 {
		t.Fatalf("%+v", got)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("only the borrowed work is charged: %+v", got.Lines)
	}
	line := got.Lines[0]
	if line.EmployeeID != zhang || line.EmployeeName != "张三" || line.ProjectName != "跨BU项目" {
		t.Fatalf("%+v", line)
	}
	if line.SupplyBU.ID != f.buA || line.SupplyBU.Name != "T-结算A" ||
		line.DemandBU.ID != f.buB || line.DemandBU.Name != "T-结算B" {
		t.Fatalf("%+v", line)
	}
	if line.BaseLevel != "mid" || line.ManMonths != 1 || line.Rate != 30000 || line.Amount != 30000 {
		t.Fatalf("%+v", line)
	}
	if got.Total != 30000 {
		t.Fatalf("total = %v, want 30000", got.Total)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines`); n != 0 {
		t.Fatalf("a draft must not write lines, found %d", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_periods`); n != 0 {
		t.Fatalf("a draft must not write a period, found %d", n)
	}
}

// What a month cannot price is listed rather than guessed at, and the close refuses while the list is not empty: the
// fix belongs in the org data, so no money is silently dropped.
func TestSettlementDraftListsWhatBlocksTheClose(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	orphan := f.env.QueryInt(t, `INSERT INTO departments (name, kind) VALUES ('T-无BU部门', 'delivery') RETURNING id`)
	breaking := f.projectIn(t, orphan, "挂在无BU部门的项目")

	wang := f.person(t, "王五", orphan, "mid") // a department no BU sits above
	f.env.Assignment(t, wang, across, 100, "2026-01-01", "")
	zhao := f.person(t, "赵六", 0, "mid") // no department at all
	f.env.Assignment(t, zhao, across, 100, "2026-01-01", "")
	qian := f.person(t, "钱七", f.teamA, "senior") // a level nobody has priced
	f.env.Assignment(t, qian, across, 100, "2026-01-01", "")
	sun := f.person(t, "孙八", f.teamA, "mid")
	f.env.Assignment(t, sun, breaking, 100, "2026-01-01", "")

	got := f.month(t, f.finance, "2026-09")
	if got.CanClose || got.BlockedReason != "anomalies" {
		t.Fatalf("%+v", got)
	}
	if len(got.Lines) != 0 || got.Total != 0 {
		t.Fatalf("nothing here can be priced: %+v", got)
	}
	reasons := map[string]string{}
	supply := map[string]int{}
	for _, a := range got.Anomalies {
		if a.Month != "2026-09" {
			t.Fatalf("an anomaly of September names September: %+v", a)
		}
		reasons[a.EmployeeName] = a.Reason
		supply[a.EmployeeName] = a.SupplyBUID
	}
	wantReasons := map[string]string{
		"王五": "no_supply_bu",
		"赵六": "no_department",
		"钱七": "no_rate",
		"孙八": "project_without_bu",
	}
	for name, reason := range wantReasons {
		if reasons[name] != reason {
			t.Fatalf("%s: reason = %q, want %q (%+v)", name, reasons[name], reason, got.Anomalies)
		}
	}
	if supply["王五"] != 0 || supply["孙八"] != f.buA {
		t.Fatalf("a BU that could not be resolved is 0, a resolved one is its id: %+v", supply)
	}

	r := f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-09/close", nil)
	wantCoded(t, r, 409, "SETTLEMENT_CANNOT_CLOSE", map[string]any{"month": "2026-09", "count": float64(4)})
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_periods`); n != 0 {
		t.Fatalf("a refused close must not leave a period, found %d", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines`); n != 0 {
		t.Fatalf("a refused close must not leave lines, found %d", n)
	}
}

// Closing freezes the month: the lines go to the table, the month reads back from them, and neither a later price nor
// a second close can move it.
func TestSettlementCloseFreezesTheMonth(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")

	got := f.close(t, "2026-09")
	if got.Status != "closed" || got.ClosedBy != "u-setl-finance" || got.ClosedByName != "u-setl-finance" ||
		got.ClosedAt == nil {
		t.Fatalf("%+v", got)
	}
	if got.ClosedThrough != "2026-09" || got.CanClose || got.BlockedReason != "" {
		t.Fatalf("%+v", got)
	}
	if len(got.Lines) != 1 || got.Lines[0].ID == 0 || got.Total != 30000 {
		t.Fatalf("%+v", got)
	}
	if got.Lines[0].Kind != "regular" || got.Lines[0].AdjustsMonth != "" {
		t.Fatalf("%+v", got.Lines[0])
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines WHERE kind = 'regular'`); n != 1 {
		t.Fatalf("the close writes the month's own lines, found %d", n)
	}

	// a raise in October must not reach back into a month that is already settled
	want(t, f.env.Do(t, f.finance, "POST", "/api/settlement/rates", rate("mid", 40000, "2026-10-01")), 201)
	again := f.month(t, f.finance, "2026-09")
	if again.Status != "closed" || again.Total != 30000 || again.Lines[0].Rate != 30000 {
		t.Fatalf("%+v", again)
	}
	if again.ClosedBy != "u-setl-finance" || again.ClosedAt == nil {
		t.Fatalf("%+v", again)
	}

	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-09/close", nil),
		409, "SETTLEMENT_ALREADY_CLOSED", map[string]any{"month": "2026-09"})

	// October is the next month, and its draft is priced with the new card
	october := f.month(t, f.finance, "2026-10")
	if !october.CanClose || october.Total != 40000 || len(october.Lines) != 1 || october.Lines[0].Rate != 40000 {
		t.Fatalf("%+v", october)
	}
	if october.ClosedThrough != "2026-09" {
		t.Fatalf("%+v", october)
	}
}

// Months are closed in order: none may be skipped, because a month closed out of turn would hide the months it jumped
// over, and the refusal names the month that is next.
func TestSettlementCloseFollowsTheCalendar(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")

	// the very first close picks the month the company starts settling in
	f.close(t, "2026-09")

	wantCoded(t, f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-11/close", nil),
		409, "SETTLEMENT_OUT_OF_ORDER", map[string]any{"month": "2026-10"})

	// a draft says the same thing before anyone tries
	november := f.month(t, f.finance, "2026-11")
	if november.CanClose || november.BlockedReason != "order" || november.ClosedThrough != "2026-09" {
		t.Fatalf("%+v", november)
	}
	august := f.month(t, f.finance, "2026-08")
	if august.CanClose || august.BlockedReason != "order" {
		t.Fatalf("a month behind a closed one is not settled after it: %+v", august)
	}

	f.close(t, "2026-10")
	if october := f.month(t, f.finance, "2026-10"); october.ClosedThrough != "2026-10" {
		t.Fatalf("%+v", october)
	}
}

// A closed month keeps the numbers it was closed with, and a correction that reaches back to it is written into the
// closing month: the difference in man-months, at the rate that month was settled with.
func TestSettlementCloseCorrectsClosedMonths(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	assignment := f.env.Assignment(t, zhang, across, 100, "2026-01-01", "")

	if got := f.close(t, "2026-09"); got.Total != 30000 {
		t.Fatalf("%+v", got)
	}

	// the person really left on the 15th, so September holds half of the man-month it was closed with. October holds
	// nothing of its own - and still owes the correction.
	f.env.Exec(t, `UPDATE project_assignments SET status = 'left', leave_date = '2026-09-16' WHERE id = $1`, assignment)

	october := f.close(t, "2026-10")
	if len(october.Lines) != 1 {
		t.Fatalf("October holds the correction and nothing else: %+v", october.Lines)
	}
	adjustment := october.Lines[0]
	if adjustment.Kind != "adjustment" || adjustment.AdjustsMonth != "2026-09" {
		t.Fatalf("%+v", adjustment)
	}
	if adjustment.ManMonths != -0.5 || adjustment.Rate != 30000 || adjustment.Amount != -15000 {
		t.Fatalf("%+v", adjustment)
	}
	if adjustment.SupplyBU.ID != f.buA || adjustment.DemandBU.ID != f.buB || adjustment.EmployeeID != zhang {
		t.Fatalf("%+v", adjustment)
	}
	if october.Total != -15000 {
		t.Fatalf("total = %v, want -15000", october.Total)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines WHERE adjusts_month = '2026-09-01'`); n != 1 {
		t.Fatalf("the correction is written once, found %d", n)
	}

	// September still reads what it was closed with: a correction belongs to the month that found it
	september := f.month(t, f.finance, "2026-09")
	if september.Status != "closed" || september.Total != 30000 || len(september.Lines) != 1 {
		t.Fatalf("%+v", september)
	}
	if september.Lines[0].ManMonths != 1 || september.Lines[0].Amount != 30000 {
		t.Fatalf("%+v", september.Lines[0])
	}
}

// Closing is finance's job, and a BU leader reads only the pairs their own BU is one side of.
func TestSettlementMonthPermissionsAndReach(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	// a pair touching the leader's BU, and one between two BUs that are not theirs
	mine := f.projectIn(t, f.buB, "借到B的项目")
	buC := f.env.Department(t, "T-结算C", 0)
	buD := f.env.Department(t, "T-结算D", 0)
	theirs := f.projectIn(t, buD, "C借给D的项目")
	zhang := f.person(t, "张三", f.teamA, "mid")
	f.env.Assignment(t, zhang, mine, 100, "2026-01-01", "")
	zhou := f.person(t, "周九", buC, "mid")
	f.env.Assignment(t, zhou, theirs, 100, "2026-01-01", "")
	// and something nobody can price, which is no BU's business
	zhao := f.person(t, "赵六", 0, "mid")
	f.env.Assignment(t, zhao, mine, 100, "2026-01-01", "")

	want(t, f.env.Do(t, testutil.Anonymous, "GET", "/api/settlement/months/2026-09", nil), 401)
	want(t, f.env.Do(t, testutil.User("t-none"), "GET", "/api/settlement/months/2026-09", nil), 403)

	// finance reads every pair, and the anomalies with them
	all := f.month(t, f.finance, "2026-09")
	if len(all.Lines) != 2 || all.Total != 60000 || len(all.Anomalies) != 1 {
		t.Fatalf("%+v", all)
	}

	// the leader reads the pair their BU lends, and neither the other pair nor the unplaceable one
	seen := f.month(t, f.leader, "2026-09")
	if len(seen.Lines) != 1 || seen.Lines[0].EmployeeName != "张三" || seen.Total != 30000 {
		t.Fatalf("%+v", seen)
	}
	if len(seen.Anomalies) != 0 {
		t.Fatalf("%+v", seen.Anomalies)
	}

	want(t, f.env.Do(t, f.leader, "POST", "/api/settlement/months/2026-09/close", nil), 403)

	// a month the format cannot express is a bad request, not an empty month
	wantCoded(t, f.env.Do(t, f.finance, "GET", "/api/settlement/months/2026-13", nil),
		400, "SETTLEMENT_MONTH_INVALID", nil)
	wantCoded(t, f.env.Do(t, f.finance, "GET", "/api/settlement/months/nope", nil),
		400, "SETTLEMENT_MONTH_INVALID", nil)
}

// Two closers press the button at the same instant. The advisory lock lets one of them write and makes the other wait
// for it; the one that waited then finds the month closed instead of writing the month a second time. A duplicate set
// of lines would be invisible by amount - they would be free-riding on the same month - and only a count catches them.
func TestSettlementCloseTwiceAtOnceWritesOneMonth(t *testing.T) {
	f := newCloseFixture(t)
	f.price(t, "mid", 30000)
	across := f.projectIn(t, f.buB, "跨BU项目")
	// enough lines that the writing transaction is not over before the others reach the lock
	const lines = 30
	for i := 0; i < lines; i++ {
		who := f.person(t, fmt.Sprintf("并发张三%02d", i), f.teamA, "mid")
		f.env.Assignment(t, who, across, 100, "2026-01-01", "")
	}

	const closers = 6
	results := make([]*testutil.Resp, closers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i] = f.env.Do(t, f.finance, "POST", "/api/settlement/months/2026-09/close", nil)
		}()
	}
	close(start)
	wg.Wait()

	closed := 0
	for _, r := range results {
		switch r.Status {
		case 200:
			closed++
		case 409:
			wantCoded(t, r, 409, "SETTLEMENT_ALREADY_CLOSED", map[string]any{"month": "2026-09"})
		default:
			t.Fatalf("a close answers 200 or 409, got %s", r)
		}
	}
	if closed != 1 {
		t.Fatalf("%d of %d closers reported a close of the same month, want 1", closed, closers)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_periods`); n != 1 {
		t.Fatalf("the month has %d periods, want 1", n)
	}
	if n := f.env.QueryInt(t, `SELECT count(*) FROM settlement_lines WHERE kind = 'regular'`); n != lines {
		t.Fatalf("the month has %d lines, want %d", n, lines)
	}
}

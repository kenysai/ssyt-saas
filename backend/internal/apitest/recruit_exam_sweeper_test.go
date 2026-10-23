//go:build integration

package apitest

import (
	"strings"
	"sync"
	"testing"

	"github.com/dgt-saas/backend/internal/testutil"
)

// overdue puts the deadline of an exam being answered a number of seconds in the past.
func overdue(t *testing.T, env *testutil.Env, eid, secondsAgo int) {
	t.Helper()
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - make_interval(secs => $2) WHERE id = $1`, eid, secondsAgo)
}

func TestExamSweeperClosesWhatIsOverdue(t *testing.T) {
	env := testutil.New(t)
	c1, c2, c3, c4, c5 := examCandidate(t, env, 0), examCandidate(t, env, 0), examCandidate(t, env, 0), examCandidate(t, env, 0), examCandidate(t, env, 0)

	due, dueToken := seedStartedExam(t, env, c1, 600)
	want(t, examPub(t, env, "PUT", dueToken, "/answers", map[string]any{"seq": 1, "answers": answersOf("A", []string{"A", "C"}, "保存过的", "")}), 200)
	overdue(t, env, due, 120)

	inGrace, _ := seedStartedExam(t, env, c2, 600)
	overdue(t, env, inGrace, 30) // the minute of grace is not over

	inTime, _ := seedStartedExam(t, env, c3, 600)

	notStarted, _ := seedSentExam(t, env, c4, 600)
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() - interval '1 day' WHERE id = $1`, notStarted)

	done, doneToken := seedStartedExam(t, env, c5, 600)
	want(t, examPub(t, env, "POST", doneToken, "/submit", map[string]any{"answers": answersOf("A", nil, "", "")}), 200)
	overdue(t, env, done, 3600) // submitted already: the deadline means nothing now
	env.Exec(t, `UPDATE written_exams SET deadline_at = now() - interval '1 hour' WHERE id = $1`, done)
	submittedAt := examStr(t, env, done, "submitted_at")

	if n := env.ExamSweep(t); n != 1 {
		t.Fatalf("one exam was overdue, the sweeper closed %d", n)
	}
	if examStr(t, env, due, "status") != "submitted" || examStr(t, env, due, "submit_kind") != "server_timeout" || examStr(t, env, due, "auto_submitted") != "true" {
		t.Error("the overdue exam is closed by the server")
	}
	if got := examStr(t, env, due, "answers"); !strings.Contains(got, "保存过的") {
		t.Errorf("with the answers saved last: %s", got)
	}
	if examStr(t, env, due, "objective_score") != "40" {
		t.Errorf("graded: %s", examStr(t, env, due, "objective_score"))
	}
	if ev := events(t, env, c1); len(ev) != 1 || ev[0][0] != "笔试已交卷" || ev[0][1] != "候选人已通过笔试链接交卷（系统按最后保存的答案交卷）" || ev[0][4] != "" {
		t.Errorf("timeline %v", ev)
	}
	for name, id := range map[string]int{"in the grace": inGrace, "in time": inTime} {
		if examStr(t, env, id, "status") != "sent" {
			t.Errorf("an exam %s is not touched", name)
		}
	}
	if examStr(t, env, notStarted, "status") != "sent" || examStr(t, env, notStarted, "started_at") != "" {
		t.Error("an exam nobody started is not touched")
	}
	if examStr(t, env, done, "submit_kind") != "candidate" || examStr(t, env, done, "submitted_at") != submittedAt {
		t.Error("a submitted exam is not touched")
	}
	if n := env.ExamSweep(t); n != 0 {
		t.Errorf("a second pass has nothing to do, closed %d", n)
	}
	// the grace is over now: closed on the next pass
	overdue(t, env, inGrace, 61)
	if n := env.ExamSweep(t); n != 1 || examStr(t, env, inGrace, "status") != "submitted" {
		t.Errorf("after the grace: %d", n)
	}
}

func TestExamSweeperClosesAnExamWithoutALimitWhenItsLinkEnds(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, _ := seedStartedExam(t, env, cid, 0)
	env.Exec(t, `UPDATE written_exams SET token_expiry = now() - interval '2 minutes', deadline_at = now() - interval '2 minutes' WHERE id = $1`, eid)
	if n := env.ExamSweep(t); n != 1 || examStr(t, env, eid, "submit_kind") != "server_timeout" {
		t.Errorf("closed %d", n)
	}
}

func TestExamSweeperClosesTheExamOfACandidateInTheBin(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, _ := seedStartedExam(t, env, cid, 600)
	want(t, env.Do(t, recA, "DELETE", cpath(cid, ""), nil), 204)
	overdue(t, env, eid, 300)
	if n := env.ExamSweep(t); n != 1 || examStr(t, env, eid, "status") != "submitted" {
		t.Errorf("closed %d", n)
	}
}

// Two sweepers at once (two instances): every overdue exam is closed once, with one timeline event.
func TestExamSweepersDoNotDoTheSameExamTwice(t *testing.T) {
	env := testutil.New(t)
	var cids []int
	for i := 0; i < 8; i++ {
		cid := examCandidate(t, env, 0)
		eid, _ := seedStartedExam(t, env, cid, 600)
		overdue(t, env, eid, 300)
		cids = append(cids, cid)
	}
	var wg sync.WaitGroup
	counts := make([]int, 3)
	start := make(chan struct{})
	for i := range counts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			counts[i] = env.ExamSweep(t)
		}(i)
	}
	close(start)
	wg.Wait()
	if total := counts[0] + counts[1] + counts[2]; total != 8 {
		t.Errorf("8 exams were overdue, the sweepers closed %v", counts)
	}
	for _, cid := range cids {
		if n := env.QueryInt(t, `SELECT count(*) FROM candidate_timeline_events WHERE candidate_id = $1 AND event_type = '笔试已交卷'`, cid); n != 1 {
			t.Errorf("candidate %d has %d submission events", cid, n)
		}
	}
}

// Where the sweeper is not running, HR's reading closes the overdue exam first: nobody sees an exam "in progress"
// that should have been handed in.
func TestExamListClosesWhatIsOverdue(t *testing.T) {
	env := testutil.New(t)
	cid := examCandidate(t, env, 0)
	eid, _ := seedStartedExam(t, env, cid, 600)
	overdue(t, env, eid, 300)
	r := env.Do(t, recA, "GET", epath(cid, ""), nil)
	want(t, r, 200)
	var list []map[string]any
	r.Decode(t, &list)
	if len(list) != 1 || list[0]["display_state"] != "submitted" || list[0]["submit_kind"] != "server_timeout" {
		t.Errorf("list %v", list)
	}
}

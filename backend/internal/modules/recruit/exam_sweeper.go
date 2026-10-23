package recruit

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// Closing an exam whose time has run out. The browser hands the exam in when its countdown ends, but a closed tab or a
// dead connection never does: the server closes it itself, with the answers saved last, once the deadline and the grace
// have passed. The sweeper does it every few seconds for every candidate; the HR list does it for one candidate before
// it reads, and a request on the link does it for its own exam, so that no exam is shown as being answered when it
// should have been handed in even where the sweeper is not running. Closing is safe to do from several places and
// several instances at once: the exam row is locked (SKIP LOCKED) and checked again under the lock.

const examSweepEvery = 30 * time.Second

// closeTimedOut hands in the exam in l with the answers saved last (server_timeout). The row is locked by the caller. It
// does nothing, and says so, when somebody handed it in a moment before.
func (e *Exam) closeTimedOut(ctx context.Context, tx pgx.Tx, l *examLinkRow) (bool, error) {
	paper, err := l.paper()
	if err != nil {
		return false, err
	}
	answers, err := l.savedAnswers()
	if err != nil {
		return false, err
	}
	var integrity examIntegrity
	_ = json.Unmarshal(l.Integrity, &integrity)
	used := 0
	if l.StartedAt != nil && l.DeadlineAt != nil {
		used = max(0, int(l.DeadlineAt.Sub(*l.StartedAt).Seconds()))
	}
	obj := gradeObjective(paper, answers)
	signals, err := json.Marshal(computeExamSignals(paper, answers, &integrity, 0, used, nil))
	if err != nil {
		return false, err
	}
	ok, err := e.repo.SubmitExam(ctx, tx, examSubmit{
		ID: l.ID, Answers: l.Answers, Kind: submitServerTimeout, Auto: true, UsedSeconds: used,
		ObjectiveScore: obj.Got, ObjectiveFull: obj.Full, Signals: signals, Integrity: l.Integrity, MaxSeq: l.SaveSeq,
	})
	if err != nil || !ok {
		return false, err
	}
	return true, e.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: l.CandidateID, Type: EventExamSubmitted,
		Content: examSubmittedContent(submitServerTimeout)})
}

// closeOverdueExam closes one exam if it is overdue; closed says whether this call did it.
func (e *Exam) closeOverdueExam(ctx context.Context, id int) (closed bool, err error) {
	err = e.repo.InTx(ctx, func(tx pgx.Tx) error {
		l, err := e.repo.LockOverdueExam(ctx, tx, id)
		if err != nil || l == nil {
			return err
		}
		closed, err = e.closeTimedOut(ctx, tx, l)
		return err
	})
	return closed, err
}

// closeOverdue closes the overdue exams of one candidate (0 = everybody's), best effort: a failure is logged and the
// caller goes on (the sweeper tries again).
func (e *Exam) closeOverdue(ctx context.Context, candidateID int) int {
	ids, err := e.repo.OverdueExamIDs(ctx, candidateID, 50)
	if err != nil {
		e.log.Error("find overdue exams", zap.Error(err))
		return 0
	}
	n := 0
	for _, id := range ids {
		closed, err := e.closeOverdueExam(ctx, id)
		if err != nil {
			e.log.Error("close an overdue exam", zap.Int("exam_id", id), zap.Error(err))
			continue
		}
		if closed {
			n++
		}
	}
	return n
}

// ExamSweeper closes overdue exams every 30 seconds until Stop.
type ExamSweeper struct {
	ex *Exam

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func newExamSweeper(e *Exam) *ExamSweeper { return &ExamSweeper{ex: e} }

// Sweep closes every overdue exam now and returns how many it closed. The tests call it (the loop is off there).
func (s *ExamSweeper) Sweep(ctx context.Context) int {
	ctx = datascope.AllAccess(ctx)
	total := 0
	for {
		n := s.ex.closeOverdue(ctx, 0)
		total += n
		if n == 0 {
			return total
		}
	}
}

// Start runs the loop until Stop. Calling it again while running does nothing.
func (s *ExamSweeper) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(examSweepEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.Sweep(ctx)
			}
		}
	}()
}

// Stop ends the loop and waits for the sweep in flight. Safe to call without Start.
func (s *ExamSweeper) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	s.wg.Wait()
}

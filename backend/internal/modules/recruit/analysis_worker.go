package recruit

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"go.uber.org/zap"
)

// Worker carries out the queued work of the intake: the analysis of candidates and the files of batch imports.
// The queue is in the database (see the comment of intake_repository.go), so there is nothing to recover after a
// restart and several instances can run side by side: each claims what is waiting, a claim that is not renewed
// runs out and the work is taken again, and one that keeps crashing stops after a few attempts.
//
// Every slot is one goroutine that claims one thing at a time, so the number of slots is the number of AI calls
// in flight for the intake (RECRUIT_AI_WORKERS per instance). A slot sleeps until Wake is called (something was
// queued in this process) or a poll comes (something was queued elsewhere, a lease ran out).
type Worker struct {
	in    *Intake
	slots int
	poll  time.Duration
	wake  chan struct{}
	log   *zap.Logger

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewWorker creates the worker with the given number of slots (at least 1).
func NewWorker(in *Intake, slots int) *Worker {
	if slots < 1 {
		slots = 1
	}
	return &Worker{in: in, slots: slots, poll: 2 * time.Second, wake: make(chan struct{}, slots), log: in.log}
}

// Wake tells the slots there is work now instead of at the next poll.
func (w *Worker) Wake() {
	for i := 0; i < w.slots; i++ {
		select {
		case w.wake <- struct{}{}:
		default:
			return
		}
	}
}

// Start runs the slots until Stop. Calling it again while running does nothing.
func (w *Worker) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(datascope.AllAccess(context.Background()))
	w.cancel = cancel
	for i := 0; i < w.slots; i++ {
		w.wg.Add(1)
		go w.slot(ctx)
	}
	w.log.Info("recruit worker started", zap.Int("slots", w.slots))
}

// Stop ends the slots: the call in flight is cancelled, its claim given back (so another worker takes it at
// once), and Stop returns when every slot is done. It is safe to call without Start.
func (w *Worker) Stop() {
	w.mu.Lock()
	cancel := w.cancel
	w.cancel = nil
	w.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	w.wg.Wait()
	w.log.Info("recruit worker stopped")
}

func (w *Worker) slot(ctx context.Context) {
	defer w.wg.Done()
	t := time.NewTicker(w.poll)
	defer t.Stop()
	for {
		for ctx.Err() == nil {
			did, err := w.step(ctx)
			if err != nil {
				w.log.Error("recruit worker step failed", zap.Error(err))
				break
			}
			if !did {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-t.C:
		}
	}
}

// Drain does everything that is waiting, in the calling goroutine, and returns when nothing is left. It is how
// the tests run the queue (RECRUIT_WORKER_DISABLED=true keeps the slots off so that nothing happens behind a
// test's back); the claims are the production ones, so several Drains at once share the work without doubling it.
func (w *Worker) Drain(ctx context.Context) error {
	ctx = datascope.AllAccess(ctx)
	for {
		did, err := w.step(ctx)
		if err != nil {
			return err
		}
		if !did {
			return nil
		}
	}
}

// step takes one waiting thing and does it; false when there was none. Analysis comes before batch files: a
// person is waiting for it.
func (w *Worker) step(ctx context.Context) (did bool, err error) {
	if _, err := w.in.repo.FailExhaustedAnalyses(ctx); err != nil {
		return false, fmt.Errorf("fail exhausted analyses: %w", err)
	}
	if err := w.in.failExhaustedBatchFiles(ctx); err != nil {
		return false, fmt.Errorf("fail exhausted batch files: %w", err)
	}
	job, err := w.in.repo.ClaimAnalysis(ctx)
	if err != nil {
		return false, err
	}
	if job != nil {
		w.safely("analysis", func() { w.in.RunAnalysis(ctx, job) })
		return true, nil
	}
	file, err := w.in.repo.ClaimBatchFile(ctx)
	if err != nil {
		return false, err
	}
	if file != nil {
		w.safely("batch file", func() { w.in.RunBatchFile(ctx, file) })
		return true, nil
	}
	return false, nil
}

// safely runs a piece of work so that a panic on one resume is logged and leaves the claim to run out (and
// count as an attempt) instead of taking the whole process down.
func (w *Worker) safely(what string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			w.log.Error("recruit worker panic", zap.String("work", what), zap.Any("panic", r), zap.ByteString("stack", debug.Stack()))
		}
	}()
	fn()
}

// ---------------------------------------------------------------- analysing a candidate

// keepLease renews a lease until ctx ends, so that a long run (a slow model, two attempts) is not taken over by
// another worker; it stops by itself when the job is no longer the worker's.
func keepLease(ctx context.Context, every time.Duration, renew func(context.Context) (bool, error), log *zap.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ok, err := renew(ctx); err != nil {
				log.Warn("could not renew a lease", zap.Error(err))
			} else if !ok {
				return
			}
		}
	}
}

// RunAnalysis does one claimed analysis (rims' _run_recovery_bg): when the candidate has no work or project
// experience yet it is read off the resume first, then the analysis master scores the resume against the
// vacancy. The result is stored only if the candidate is still what was claimed (same generation, not deleted);
// a failed step is stored as a failed analysis with its code, never as a made-up score; a run cut short by a
// shutdown gives the claim back.
func (in *Intake) RunAnalysis(ctx context.Context, job *analysisJob) {
	hb, stopHB := context.WithCancel(ctx)
	defer stopHB()
	go keepLease(hb, leaseRenewEvery, func(c context.Context) (bool, error) { return in.repo.RenewAnalysisLease(c, job.ID, job.Generation) }, in.log)

	release := func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := in.repo.ReleaseAnalysis(rctx, job.ID, job.Generation); err != nil {
			in.log.Warn("could not give an analysis back", zap.Int("candidate", job.ID), zap.Error(err))
		}
	}
	row, err := in.repo.LoadForAnalysis(ctx, in.repo.pool, job.ID)
	if err != nil {
		if cancelled(ctx, err) {
			release()
		} else if err != ErrCandidateNotFound {
			in.log.Error("could not read a candidate to analyse", zap.Int("candidate", job.ID), zap.Error(err))
		} else {
			release() // deleted since: it is picked up again if it is restored
		}
		return
	}
	if row.Generation != job.Generation || row.Status != AnalysisAnalyzing {
		return // overtaken before it began: the newer queueing has its own claim
	}
	started := time.Now()

	if !row.HasStructure {
		clean := in.ai.Clean(ctx, row.ResumeText, nil)
		if clean.Canceled || ctx.Err() != nil {
			release()
			return
		}
		if !clean.Fallback {
			if _, err := in.repo.SaveStructure(ctx, job.ID, job.Generation, clean.Structure); err != nil {
				in.log.Warn("could not save the experience read by the recovery step", zap.Int("candidate", job.ID), zap.Error(err))
			}
		}
	}

	analysis, err := in.ai.Analyze(ctx, AnalyzeInput{CleanedText: row.ResumeText, JD: row.JD, JobTitle: row.JobTitle}, AnalyzeProgress{})
	if err != nil {
		if cancelled(ctx, err) {
			release()
			return
		}
		code := failureCode(err)
		in.log.Warn("analysis failed", zap.Int("candidate", job.ID), zap.String("code", code), zap.Error(err), zap.Duration("took", time.Since(started)))
		if applied, ferr := in.repo.FailAnalysis(ctx, job.ID, job.Generation, code); ferr != nil {
			in.log.Error("could not record a failed analysis", zap.Int("candidate", job.ID), zap.Error(ferr))
		} else if !applied {
			in.log.Info("a failed analysis was dropped: the candidate changed", zap.Int("candidate", job.ID))
			release()
		}
		return
	}
	applied, err := in.repo.SaveAnalysis(ctx, job.ID, job.Generation, analysis, true)
	switch {
	case err != nil:
		in.log.Error("could not save an analysis", zap.Int("candidate", job.ID), zap.Error(err))
	case !applied:
		// Overtaken (a newer generation owns the row, and this gives nothing back) or deleted (the claim is given
		// back, so that a candidate restored from the recycle bin is analysed at once, not when the lease runs out).
		in.log.Info("an analysis was dropped: the candidate changed", zap.Int("candidate", job.ID), zap.Int("generation", job.Generation))
		release()
	default:
		in.log.Info("analysis done", zap.Int("candidate", job.ID), zap.Int("score", analysis.Score.TotalScore), zap.Duration("took", time.Since(started)))
	}
}

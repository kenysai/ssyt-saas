package recruit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// BatchFileRef is a file of a batch upload, opened one at a time (so a batch of 200 MB is never in memory at once).
type BatchFileRef struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}

// BatchInput is what the batch upload endpoint reads from the form.
type BatchInput struct {
	Actor            Actor
	Owner            datascope.Owner
	JobID            *int
	ToPool           bool
	ReserveReason    string
	ReserveDirection string
	Files            []BatchFileRef
}

// BatchStarted is the answer of the batch upload.
type BatchStarted struct {
	TaskID   string  `json:"task_id"`
	Total    int     `json:"total"`
	JobID    *int    `json:"job_id"`
	JobTitle *string `json:"job_title"`
	ToPool   bool    `json:"to_pool"`
}

// StartBatch checks the batch, stores its files and creates the task; the worker does the rest. A file the
// intake cannot take (an unsupported type, over the size limit) is part of the task as a failed file, so one bad
// file does not cost the others their import. Empty files are left out, as rims does.
func (in *Intake) StartBatch(ctx context.Context, b BatchInput) (*BatchStarted, error) {
	if len(b.Files) == 0 {
		return nil, ErrFileRequired
	}
	if len(b.Files) > resumetext.MaxBatchFiles {
		return nil, &BatchTooManyError{Max: resumetext.MaxBatchFiles}
	}
	if !b.ToPool && b.JobID == nil {
		return nil, ErrJobOrPoolRequired
	}
	reason, direction := strings.TrimSpace(b.ReserveReason), strings.TrimSpace(b.ReserveDirection)
	nb := NewBatch{OperatorID: b.Actor.ID, OperatorName: b.Actor.Name, Owner: b.Owner, ToPool: b.ToPool}
	if b.ToPool {
		if err := checkPoolFields(reason, direction); err != nil {
			return nil, err
		}
		nb.ReserveReason, nb.ReserveDirection = nullable(reason), nullable(direction)
	} else {
		title, _, err := in.repo.JobTitleAndTeam(ctx, in.repo.pool, *b.JobID)
		if errors.Is(err, ErrJobNotFound) {
			return nil, invalid("job_id", "职位不存在")
		}
		if err != nil {
			return nil, err
		}
		nb.JobID, nb.JobTitle = b.JobID, &title
	}

	// Old finished tasks go first (the table would otherwise grow for ever), with the files nobody refers to.
	if keys, err := in.repo.PurgeOldBatches(ctx); err != nil {
		in.log.Warn("could not clean up old import tasks", zap.Error(err))
	} else {
		for _, k := range keys {
			in.dropFile(k)
		}
	}

	vision := in.visionModel(ctx) != ""
	var stored []string
	cleanup := func() {
		for _, k := range stored {
			in.dropFile(k)
		}
	}
	for _, ref := range b.Files {
		if ref.Size == 0 {
			continue
		}
		name := resumetext.SanitizeFilename(ref.Name)
		data, err := readLimited(ref, resumetext.MaxFileBytes)
		if err != nil {
			cleanup()
			return nil, err
		}
		if len(data) == 0 {
			continue
		}
		kind, derr := detectFile(name, data, vision)
		if derr != nil {
			code := sseCodeFileUnsupport
			var big *FileTooLargeError
			if errors.As(derr, &big) {
				code = sseCodeFileTooLarge
			}
			nb.Files = append(nb.Files, NewBatchFile{Name: name, Size: int64(len(data)), ErrorCode: code})
			continue
		}
		key, size, err := in.storeFile(kind, data)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("store batch file: %w", err)
		}
		stored = append(stored, key)
		nb.Files = append(nb.Files, NewBatchFile{Name: name, Key: key, Size: size})
	}
	if len(nb.Files) == 0 {
		return nil, ErrBatchEmpty
	}
	id, err := in.repo.CreateBatch(ctx, nb)
	if err != nil {
		cleanup()
		return nil, err
	}
	in.svc.wakeWorker()
	return &BatchStarted{TaskID: id, Total: len(nb.Files), JobID: nb.JobID, JobTitle: nb.JobTitle, ToPool: b.ToPool}, nil
}

// readLimited reads a file of a batch up to the size limit; one over it comes back as maxBytes+1 bytes, which the
// type check turns into the too-large answer.
func readLimited(ref BatchFileRef, max int) ([]byte, error) {
	rc, err := ref.Open()
	if err != nil {
		return nil, fmt.Errorf("open uploaded file: %w", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, int64(max)+1))
	if err != nil {
		return nil, fmt.Errorf("read uploaded file: %w", err)
	}
	return data, nil
}

// BatchProgress is the progress of a task for the person who made it (an administrator may see any).
func (in *Intake) BatchProgress(ctx context.Context, actor Actor, taskID string) (*BatchProgressView, error) {
	return in.repo.GetBatchProgress(ctx, taskID, actor)
}

// ---------------------------------------------------------------- working a file

// batchInsert is a candidate a file is going to become.
type batchInsert struct {
	cand       NewIntakeCandidate
	content    string // the timeline event of the creation
	failedNote bool   // the analysis failed: add the system note
	result     BatchResult
	logs       []BatchLog
}

// batchStep is how working a file went: stopped from outside (release), over without a candidate (outcome), or
// ready to become a candidate (insert).
type batchStep struct {
	release bool
	outcome *FileOutcome
	insert  *batchInsert
}

func failedStep(code string, logs ...BatchLog) batchStep {
	return batchStep{outcome: &FileOutcome{Status: fileFailed, ErrorCode: code, Logs: logs}}
}

// failExhaustedBatchFiles fails the files whose workers died on them maxAnalysisAttempts times.
func (in *Intake) failExhaustedBatchFiles(ctx context.Context) error {
	files, err := in.repo.ExhaustedBatchFiles(ctx)
	if err != nil {
		return err
	}
	for _, f := range files {
		err := in.repo.InTx(ctx, func(tx pgx.Tx) error {
			return in.repo.FinishBatchFile(ctx, tx, f, FileOutcome{Status: fileFailed, ErrorCode: sseCodeAIFailed,
				Logs: []BatchLog{blog(logError, "file.failed", "filename", f.Filename, "code", sseCodeAIFailed)}})
		})
		if err != nil && !errors.Is(err, errLeaseLost) {
			return err
		}
	}
	return nil
}

// RunBatchFile does one claimed file of a batch import (rims' _process_one): read the text, clean it, find the
// phone number, skip it when a live candidate has it, analyse it against the vacancy (unless the batch goes to the
// talent pool), and save the candidate. The candidate, its event and the task's counters are written in one
// transaction, so a crash can never leave a candidate that the task does not know about.
func (in *Intake) RunBatchFile(ctx context.Context, f *batchFile) {
	hb, stopHB := context.WithCancel(ctx)
	defer stopHB()
	go keepLease(hb, leaseRenewEvery, func(c context.Context) (bool, error) { return in.repo.RenewBatchFileLease(c, f) }, in.log)

	release := func() {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := in.repo.ReleaseBatchFile(rctx, f); err != nil {
			in.log.Warn("could not give a batch file back", zap.Int("file", f.ID), zap.Error(err))
		}
	}
	task, err := in.repo.LoadBatchTask(ctx, f.TaskID)
	if err != nil {
		in.log.Error("could not read the task of a batch file", zap.Int("file", f.ID), zap.Error(err))
		release()
		return
	}
	started := blog(logInfo, "batch.started", "total", task.Total, "job_title", task.JobTitle, "to_pool", task.ToPool, "operator", task.OperatorName)
	if _, err := in.repo.StartBatchTask(ctx, task.ID, started); err != nil {
		in.log.Warn("could not mark the batch task as running", zap.Error(err))
	}
	if err := in.repo.BatchProgress(ctx, task.ID, f.Filename, blog(logInfo, "file.processing", "index", f.Seq, "total", task.Total, "filename", f.Filename)); err != nil {
		in.log.Warn("could not log the progress of a batch file", zap.Error(err))
	}

	step := in.workBatchFile(ctx, f, task)
	switch {
	case step.release:
		release()
	case step.insert != nil:
		in.commitBatchInsert(ctx, f, task, step.insert)
	default:
		in.finishBatchFile(ctx, f, *step.outcome)
	}
}

// finishBatchFile records a file that ended without a candidate.
func (in *Intake) finishBatchFile(ctx context.Context, f *batchFile, o FileOutcome) {
	err := in.repo.InTx(ctx, func(tx pgx.Tx) error { return in.repo.FinishBatchFile(ctx, tx, f, o) })
	switch {
	case errors.Is(err, errLeaseLost):
		in.log.Info("a batch file was taken over by another worker", zap.Int("file", f.ID))
	case err != nil:
		in.log.Error("could not record the end of a batch file", zap.Int("file", f.ID), zap.Error(err))
	}
}

// workBatchFile runs the steps before the candidate is saved.
func (in *Intake) workBatchFile(ctx context.Context, f *batchFile, task *batchTask) batchStep {
	opCtx := datascope.WithOwner(ctx, task.Owner) // what the log may name is what the uploader may see
	progress := func(l BatchLog) {
		if err := in.repo.BatchProgress(ctx, task.ID, f.Filename, l); err != nil {
			in.log.Warn("could not log the progress of a batch file", zap.Error(err))
		}
	}
	failed := func(code string) batchStep {
		return failedStep(code, blog(logError, "file.failed", "filename", f.Filename, "code", code))
	}

	file, err := in.store.Open(f.Key)
	if err != nil {
		in.log.Warn("stored batch file is missing", zap.Int("file", f.ID), zap.Error(err))
		return failed("RECRUIT_RESUME_FILE_NOT_FOUND")
	}
	data, err := io.ReadAll(io.LimitReader(file, resumetext.MaxFileBytes+1))
	file.Close()
	if err != nil {
		in.log.Warn("could not read a stored batch file", zap.Int("file", f.ID), zap.Error(err))
		return failed("RECRUIT_RESUME_FILE_NOT_FOUND")
	}
	vision := in.visionModel(ctx) != ""
	kind, derr := detectFile(f.Filename, data, vision)
	if derr != nil {
		return failed(sseCodeFileUnsupport)
	}
	text, code := in.readResume(ctx, kind, data, noEmit)
	if ctx.Err() != nil {
		return batchStep{release: true}
	}
	if code != "" {
		return failed(code)
	}
	if n := textRunes(text); n < resumetext.MinTextRunes {
		return failedStep(sseCodeTextTooShort, blog(logWarn, "file.too_short", "filename", f.Filename, "length", n))
	}

	progress(blog(logInfo, "file.cleaning", "filename", f.Filename))
	clean := in.ai.Clean(ctx, text, nil)
	if clean.Canceled || ctx.Err() != nil {
		return batchStep{release: true}
	}
	if clean.Fallback {
		progress(blog(logWarn, "file.clean_fallback", "filename", f.Filename))
	}
	phone := resolvePhone(clean.Basics.Phone, text)
	label := clean.Basics.Name
	if label == "" {
		label = f.Filename
	}
	if IsPlaceholderPhone(phone) {
		return failedStep("RECRUIT_PHONE_NOT_FOUND", blog(logWarn, "file.no_phone", "name", label, "filename", f.Filename))
	}

	holder, err := in.repo.FindIntakeHolder(opCtx, in.repo.pool, phone, 0)
	if err != nil {
		in.log.Error("duplicate check failed", zap.Int("file", f.ID), zap.Error(err))
		return failed(sseCodeSaveFailed)
	}
	if holder != nil {
		return batchStep{outcome: dupOutcome(phone, holder)}
	}

	hits, err := in.repo.FindArchiveHits(ctx, in.repo.pool, phone)
	if err != nil {
		in.log.Warn("archive check failed", zap.Int("file", f.ID), zap.Error(err))
	}
	var logs []BatchLog
	if len(hits) > 0 {
		logs = append(logs, blog(logWarn, "file.archive_hit", "name", label, "count", len(hits)))
	}

	n := intakeFields(clean, f.Filename, batchSource)
	n.Phone, n.ResumeText = phone, clean.CleanedText
	n.FileKey, n.FileName, n.FileSize, n.CreatedBy = f.Key, f.Filename, f.Size, task.OperatorID
	res := BatchResult{Name: n.Name, Phone: phone, Advantages: []string{}, JobTitle: task.JobTitle, ArchiveHitCount: len(hits)}
	content := "批量导入 · 来自文件 " + f.Filename
	bi := &batchInsert{cand: n, result: res}

	if task.ToPool {
		n2 := &bi.cand
		n2.ToPool, n2.Analysis = true, AnalysisNone
		n2.ReserveReason, n2.ReserveDirection = task.ReserveReason, task.ReserveDirection
		content += "· 直接存入储备人才库"
		progress(blog(logInfo, "file.pool_skip_analysis", "filename", f.Filename))
	} else {
		if task.JobID == nil {
			return failed(sseCodeJobNotFound)
		}
		jobTitle, jd, err := in.repo.GetJobForIntake(ctx, *task.JobID)
		if errors.Is(err, ErrJobNotFound) {
			return failed(sseCodeJobNotFound)
		}
		if err != nil {
			in.log.Error("could not read the vacancy of a batch", zap.Int("file", f.ID), zap.Error(err))
			return failed(sseCodeSaveFailed)
		}
		bi.cand.JobID = task.JobID
		progress(blog(logInfo, "file.analyzing", "filename", f.Filename))
		analysis, err := in.ai.Analyze(ctx, AnalyzeInput{CleanedText: clean.CleanedText, JD: jd, JobTitle: jobTitle}, AnalyzeProgress{})
		switch {
		case err == nil:
			bi.cand.Analysis, bi.cand.Result = AnalysisDone, analysis
			bi.result.Score = analysis.Score.TotalScore
			bi.result.Advantages = firstN(analysis.Score.CoreAdvantages, 3)
		case cancelled(ctx, err):
			return batchStep{release: true}
		default:
			// like rims, the candidate is saved with a failed analysis (and can be retried from the detail page)
			code := failureCode(err)
			in.log.Warn("analysis of a batch file failed", zap.Int("file", f.ID), zap.String("code", code), zap.Error(err))
			bi.cand.Analysis, bi.cand.AnalysisError, bi.failedNote = AnalysisFailed, code, true
			logs = append(logs, blog(logWarn, "file.analysis_failed", "name", label, "code", code))
		}
	}
	if len(hits) > 0 {
		content += fmt.Sprintf(" · ⚠ 命中历史简历库（%d 条历史记录，请复核）", len(hits))
	}
	bi.content = content

	if trash, err := in.repo.FindTrashDuplicate(opCtx, in.repo.pool, phone, 0); err != nil {
		in.log.Warn("trash duplicate lookup failed", zap.Error(err))
	} else if trash != nil {
		logs = append(logs, blog(logWarn, "file.trash_duplicate", "name", trash.Name, "id", trash.ID))
	}
	bi.logs = logs
	return batchStep{insert: bi}
}

// batchSource is the channel of every candidate a batch makes (rims).
const batchSource = "批量导入"

func firstN(s []string, n int) []string {
	if len(s) > n {
		s = s[:n]
	}
	return append([]string{}, s...)
}

// dupOutcome is the end of a file whose phone number a live candidate holds; the log names the holder only when
// the person who uploaded the batch may see it.
func dupOutcome(phone string, h *IntakeHolder) *FileOutcome {
	var l BatchLog
	if h.InScope {
		l = blog(logSkip, "file.duplicate", "phone", phone, "name", h.Name, "id", h.ID)
	} else {
		l = blog(logSkip, "file.duplicate", "phone", phone)
	}
	return &FileOutcome{Status: fileDup, Logs: []BatchLog{l}}
}

// commitBatchInsert saves the candidate of a file with the task's bookkeeping, in one transaction.
func (in *Intake) commitBatchInsert(ctx context.Context, f *batchFile, task *batchTask, bi *batchInsert) {
	err := in.repo.InTx(ctx, func(tx pgx.Tx) error {
		id, err := in.repo.InsertIntakeCandidate(ctx, tx, bi.cand)
		if err != nil {
			return err
		}
		op := task.OperatorID
		if err := in.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: id, Type: EventCreated, Content: bi.content, Operator: &op}); err != nil {
			return err
		}
		if bi.failedNote {
			if err := in.repo.AddTimelineEvent(ctx, tx, TimelineEvent{CandidateID: id, Type: EventNote, Content: failedAnalysisNote}); err != nil {
				return err
			}
		}
		bi.result.CandidateID = id
		logs := append([]BatchLog{}, bi.logs...)
		logs = append(logs, blog(logSuccess, "file.success", "name", bi.cand.Name, "score", bi.result.Score, "pool", task.ToPool))
		return in.repo.FinishBatchFile(ctx, tx, f, FileOutcome{Status: fileSuccess, CandidateID: &id, Logs: logs, Result: &bi.result})
	})
	switch {
	case err == nil:
	case errors.Is(err, errLeaseLost):
		in.log.Info("a batch file was taken over by another worker", zap.Int("file", f.ID))
	case errors.Is(err, errPhoneUnique):
		// somebody saved the same number between the check and the insert: the same end as a duplicate found by
		// the check
		opCtx := datascope.WithOwner(ctx, task.Owner)
		holder, herr := in.repo.FindIntakeHolder(opCtx, in.repo.pool, bi.cand.Phone, 0)
		if herr != nil || holder == nil {
			in.log.Error("a batch file hit the phone index but its holder is gone", zap.Int("file", f.ID), zap.Error(herr))
			in.finishBatchFile(ctx, f, FileOutcome{Status: fileFailed, ErrorCode: sseCodeSaveFailed,
				Logs: []BatchLog{blog(logError, "file.failed", "filename", f.Filename, "code", sseCodeSaveFailed)}})
			return
		}
		in.finishBatchFile(ctx, f, *dupOutcome(bi.cand.Phone, holder))
	default:
		in.log.Error("could not save a batch candidate", zap.Int("file", f.ID), zap.Error(err))
		in.finishBatchFile(ctx, f, FileOutcome{Status: fileFailed, ErrorCode: sseCodeSaveFailed,
			Logs: []BatchLog{blog(logError, "file.failed", "filename", f.Filename, "code", sseCodeSaveFailed)}})
	}
}

package recruitment

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/dgt-saas/backend/internal/pkg/batchprogress"
	"github.com/dgt-saas/backend/internal/pkg/resumetext"
)

// maxBatchConcurrency bounds how many resumes are parsed/scored at once per
// batch job, so a large upload doesn't exhaust the AI provider's rate limit
// or the storage/DB connection pool. rims-bodao ran these fully sequentially
// on a single background thread; a small worker pool keeps overall latency
// down without the unbounded-concurrency risk of one goroutine per file.
const maxBatchConcurrency = 4

// BatchFile is a single resume file read into memory by the handler before
// handing off to the background pipeline (multipart file handles don't
// survive past the request, so content must be read eagerly).
type BatchFile struct {
	Filename string
	Content  []byte
	// Err, if set, marks a file the handler already rejected (e.g. over the
	// per-file size cap); it is recorded as that file's failure.
	Err error
}

// StartBatchImport reads job/operator context, generates a task ID, and
// kicks off asynchronous processing of each file. It returns immediately
// with the task ID; progress is polled via GetBatchProgress.
func (s *Service) StartBatchImport(ctx context.Context, jobID int, files []BatchFile, operatorID int) (string, error) {
	job, err := s.repo.GetJobByID(ctx, jobID)
	if err != nil {
		return "", fmt.Errorf("failed to get job: %w", err)
	}
	if job == nil {
		return "", ErrJobNotFound
	}

	taskID, err := randomTaskID()
	if err != nil {
		return "", fmt.Errorf("failed to generate task id: %w", err)
	}

	operator := ""
	if operatorID > 0 {
		operator = strconv.Itoa(operatorID)
	}

	if _, err := s.batchProgress.Create(ctx, taskID, len(files), operator); err != nil {
		return "", fmt.Errorf("failed to create batch task: %w", err)
	}

	// The background pipeline outlives the request; use a fresh context so
	// it isn't cancelled when the HTTP handler returns.
	go s.runBatchImport(context.Background(), taskID, job, files, operatorID)

	return taskID, nil
}

// GetBatchProgress returns the current snapshot for a batch import task, or
// nil if the task doesn't exist (never created, or its 1h TTL expired).
func (s *Service) GetBatchProgress(ctx context.Context, taskID string) (*batchprogress.Task, error) {
	return s.batchProgress.Get(ctx, taskID)
}

func (s *Service) runBatchImport(ctx context.Context, taskID string, job *Job, files []BatchFile, operatorID int) {
	_ = s.batchProgress.Update(ctx, taskID, func(t *batchprogress.Task) {
		t.Status = batchprogress.StatusRunning
	})
	_ = s.batchProgress.AppendLog(ctx, taskID, fmt.Sprintf("=== 批量导入任务启动 · 共 %d 份简历 · 目标职位：%s ===", len(files), job.Title))

	// One aggregator goroutine owns all Redis writes for this task (see
	// batchprogress.Store.Update's concurrency note); workers only send
	// results over a channel rather than writing progress themselves.
	type fileOutcome struct {
		log     string
		success bool
		dup     bool
		fail    bool
		result  *batchprogress.Result
	}
	outcomes := make(chan fileOutcome, len(files))

	var wg sync.WaitGroup
	sem := make(chan struct{}, maxBatchConcurrency)
	// dedupMu serializes the phone-based check-then-insert in
	// processBatchFile: without it, two goroutines processing duplicate
	// resumes in the same batch could both pass the "not found" check before
	// either inserts, creating two candidate rows for the same phone number.
	var dedupMu sync.Mutex
	for idx, file := range files {
		wg.Add(1)
		go func(idx int, file BatchFile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			outcomes <- s.processBatchFile(ctx, idx, len(files), file, job, operatorID, &dedupMu)
		}(idx, file)
	}

	go func() {
		wg.Wait()
		close(outcomes)
	}()

	var successCount, dupCount, failCount int
	var results []batchprogress.Result
	for o := range outcomes {
		_ = s.batchProgress.AppendLog(ctx, taskID, o.log)
		switch {
		case o.success:
			successCount++
			if o.result != nil {
				results = append(results, *o.result)
			}
		case o.dup:
			dupCount++
		case o.fail:
			failCount++
		}
		_ = s.batchProgress.Update(ctx, taskID, func(t *batchprogress.Task) {
			t.Done++
			t.SuccessCount = successCount
			t.DupCount = dupCount
			t.FailCount = failCount
			t.Results = results
		})
	}

	_ = s.batchProgress.AppendLog(ctx, taskID, fmt.Sprintf("=== 任务完成 成功 %d 跳过 %d 失败 %d ===", successCount, dupCount, failCount))
	_ = s.batchProgress.Update(ctx, taskID, func(t *batchprogress.Task) {
		t.Status = batchprogress.StatusDone
		t.CurrentFile = ""
	})
}

func (s *Service) processBatchFile(ctx context.Context, idx, total int, file BatchFile, job *Job, operatorID int, dedupMu *sync.Mutex) (outcome struct {
	log     string
	success bool
	dup     bool
	fail    bool
	result  *batchprogress.Result
}) {
	prefix := fmt.Sprintf("(%d/%d) %s", idx+1, total, file.Filename)

	if file.Err != nil {
		outcome.log = fmt.Sprintf("%s ✗ 文件被拒绝：%v", prefix, file.Err)
		outcome.fail = true
		return
	}

	text, err := resumetext.Extract(filepath.Ext(file.Filename), file.Content)
	if err != nil {
		outcome.log = fmt.Sprintf("%s ✗ 文本抽取失败：%v", prefix, err)
		outcome.fail = true
		return
	}
	if len(strings.TrimSpace(text)) < 40 {
		outcome.log = fmt.Sprintf("%s ⚠ 抽出文本过短，疑似图片型 PDF，跳过", prefix)
		outcome.fail = true
		return
	}

	basics := ExtractResumeBasics(text)
	if basics.Phone == "" {
		outcome.log = fmt.Sprintf("%s ⚠ 无法识别手机号，跳过", prefix)
		outcome.fail = true
		return
	}
	if basics.Name == "" {
		basics.Name = NameFromFilename(strings.TrimSuffix(file.Filename, filepath.Ext(file.Filename)))
	}

	// Check-then-insert must be atomic relative to other goroutines in this
	// batch, or two duplicate resumes processed concurrently could both pass
	// the dedup check before either inserts.
	dedupMu.Lock()
	candidate, dupErr := s.createDedupedCandidate(ctx, basics)
	dedupMu.Unlock()

	if dupErr != nil {
		outcome.log = fmt.Sprintf("%s ✗ 查重/入库失败：%v", prefix, dupErr)
		outcome.fail = true
		return
	}
	if candidate == nil {
		outcome.log = fmt.Sprintf("%s ⏭ 手机号 %s 已存在，跳过", prefix, basics.Phone)
		outcome.dup = true
		return
	}

	storageKey, size, err := s.storage.Save(fmt.Sprintf("candidates/%d", candidate.ID), filepath.Ext(file.Filename), bytes.NewReader(file.Content))
	if err != nil {
		outcome.log = fmt.Sprintf("%s ⚠ %s 已入库但简历文件存储失败：%v", prefix, candidate.Name, err)
		outcome.success = true
		return
	}
	fileSize := int(size)
	att := &CandidateAttachment{
		CandidateID: candidate.ID,
		Name:        file.Filename,
		FileType:    strPtr("resume"),
		StorageKey:  &storageKey,
		FileSize:    &fileSize,
	}
	if operatorID > 0 {
		att.UploadedBy = &operatorID
	}
	_ = s.repo.CreateCandidateAttachment(ctx, att)

	if err := s.repo.CreateApplication(ctx, appFor(candidate.ID, job.ID)); err != nil {
		// Candidate + resume are already saved; a failed application link
		// shouldn't roll that back, just surface it in the log.
		outcome.log = fmt.Sprintf("%s ⚠ %s 已入库但关联职位失败：%v", prefix, candidate.Name, err)
		outcome.success = true
		return
	}

	score, err := s.analyzeCandidateResumeText(ctx, candidate.ID, text, job.ID)
	if err != nil {
		outcome.log = fmt.Sprintf("%s ✓ %s 已入库，AI 评分失败：%v", prefix, candidate.Name, err)
		outcome.success = true
		return
	}

	outcome.log = fmt.Sprintf("%s ✓ %s · AI %d 分 · 已入库", prefix, candidate.Name, score.TotalScore)
	outcome.success = true
	outcome.result = &batchprogress.Result{
		CandidateID: candidate.ID,
		Name:        candidate.Name,
		Phone:       candidate.Phone,
		Score:       score.TotalScore,
		Advantages:  firstN(score.CoreAdvantages, 3),
		JobTitle:    job.Title,
	}
	return
}

func appFor(candidateID, jobID int) *Application {
	return &Application{
		CandidateID: candidateID,
		JobID:       jobID,
		Status:      CandidateStatusResumeUploaded,
	}
}

// createDedupedCandidate checks for an existing candidate by phone and, if
// none exists, creates one. Returns (nil, nil) if a duplicate was found (not
// an error - the caller treats that as a normal "skip" outcome). Callers in
// the batch pipeline must hold dedupMu for the duration of this call.
func (s *Service) createDedupedCandidate(ctx context.Context, basics ResumeBasics) (*Candidate, error) {
	existing, err := s.repo.GetCandidateByPhone(ctx, basics.Phone)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate: %w", err)
	}
	if existing != nil {
		return nil, nil
	}

	candidate := &Candidate{
		Name:   basics.Name,
		Phone:  basics.Phone,
		Source: "批量导入",
		Status: CandidateStatusResumeUploaded,
	}
	if basics.Email != "" {
		candidate.Email = &basics.Email
	}
	if basics.YearsOfExperience > 0 {
		candidate.Experience = &basics.YearsOfExperience
	}

	if err := s.repo.CreateCandidate(ctx, candidate); err != nil {
		return nil, fmt.Errorf("failed to create candidate: %w", err)
	}

	return candidate, nil
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func randomTaskID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

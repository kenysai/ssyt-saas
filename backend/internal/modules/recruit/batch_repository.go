package recruit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dgt-saas/backend/internal/pkg/datascope"
	"github.com/jackc/pgx/v5"
)

// Batch import: a task row (resume_import_tasks) with the parameters the worker needs, and a row per file
// (resume_import_task_files). The files are stored, so the work survives a restart and can be done by any
// instance; a file is claimed like an analysis (a lease, FOR UPDATE SKIP LOCKED), and the files of one task go
// one at a time in the order they were uploaded, which keeps the log readable and makes "the second of two
// resumes with the same number is the duplicate" mean what it says.

// Statuses of a task and of a file.
const (
	taskPending = "pending"
	taskRunning = "running"
	taskDone    = "done"

	filePending = "pending"
	fileRunning = "running"
	fileSuccess = "success"
	fileDup     = "dup"
	fileFailed  = "failed"
)

const (
	// maxBatchLogs is how many log entries a task keeps; past it the oldest are dropped down to keepBatchLogs.
	maxBatchLogs  = 500
	keepBatchLogs = 400
	// batchLogsShown is what the progress endpoint returns.
	batchLogsShown = 80
	// batchTaskTTL is how long a finished task stays (the progress page is the only reader).
	batchTaskTTL = time.Hour
)

// Log levels.
const (
	logInfo    = "info"
	logSuccess = "success"
	logSkip    = "skip"
	logWarn    = "warn"
	logError   = "error"
)

// BatchLog is one line of a task's log. It carries no sentence: Key says what happened (the frontend words it in
// its language) and Params fill it in.
type BatchLog struct {
	At     time.Time      `json:"at"`
	Level  string         `json:"level"`
	Key    string         `json:"key"`
	Params map[string]any `json:"params,omitempty"`
}

func blog(level, key string, kv ...any) BatchLog {
	l := BatchLog{At: time.Now().UTC(), Level: level, Key: key}
	if len(kv) > 0 {
		l.Params = map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			l.Params[kv[i].(string)] = kv[i+1]
		}
	}
	return l
}

// BatchResult is one candidate a task made.
type BatchResult struct {
	CandidateID     int      `json:"candidate_id"`
	Name            string   `json:"name"`
	Phone           string   `json:"phone"`
	Score           int      `json:"score"`
	Advantages      []string `json:"advantages"`
	JobTitle        *string  `json:"job_title"` // null: the talent pool
	ArchiveHitCount int      `json:"archive_hit_count"`
}

// scopeSnapshot is the uploader's owner scope as stored in the task.
type scopeSnapshot struct {
	Mode    datascope.OwnerMode `json:"mode"`
	UserID  string              `json:"user_id"`
	DeptIDs []int               `json:"dept_ids"`
}

func (s scopeSnapshot) owner() datascope.Owner {
	return datascope.Owner{Mode: s.Mode, UserID: s.UserID, DeptIDs: s.DeptIDs}
}

// newTaskID is a random, unguessable id of 32 hex characters.
func newTaskID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// appendLogsSQL appends the entries in $%d (a JSON array) to the task's logs and keeps the last keepBatchLogs
// of them when there are more than maxBatchLogs, in one statement.
const appendLogsSQL = `logs = (
		SELECT COALESCE(jsonb_agg(e ORDER BY ord), '[]'::jsonb)
		FROM jsonb_array_elements(logs || $%[1]d::jsonb) WITH ORDINALITY AS t(e, ord)
		WHERE jsonb_array_length(logs || $%[1]d::jsonb) <= %[2]d OR ord > jsonb_array_length(logs || $%[1]d::jsonb) - %[3]d)`

// logsJSON is the JSON array of log lines ([] for none: concatenating a JSON null would add a null entry).
func logsJSON(logs []BatchLog) []byte {
	if len(logs) == 0 {
		return []byte(`[]`)
	}
	return mustJSON(logs)
}

func logsSQL(param int) string { return fmt.Sprintf(appendLogsSQL, param, maxBatchLogs, keepBatchLogs) }

// ---------------------------------------------------------------- creating a task

// NewBatchFile is a file of a new task: stored (Key), or already failed (ErrorCode) because it could not even be
// stored (a type or size the intake does not take).
type NewBatchFile struct {
	Name      string
	Key       string
	Size      int64
	ErrorCode string
}

// NewBatch is a task to create.
type NewBatch struct {
	OperatorID, OperatorName string
	Owner                    datascope.Owner
	JobID                    *int
	JobTitle                 *string
	ToPool                   bool
	ReserveReason            *string
	ReserveDirection         *string
	Files                    []NewBatchFile
}

// CreateBatch stores the task and its files and returns the task id. A file that is already failed counts as
// done and failed; a task with nothing left to do is finished at once.
func (r *Repository) CreateBatch(ctx context.Context, b NewBatch) (string, error) {
	id, err := newTaskID()
	if err != nil {
		return "", err
	}
	scope := mustJSON(scopeSnapshot{Mode: b.Owner.Mode, UserID: b.Owner.UserID, DeptIDs: b.Owner.DeptIDs})
	failed, pending := 0, 0
	var logs []BatchLog
	for _, f := range b.Files {
		if f.ErrorCode != "" {
			failed++
			logs = append(logs, blog(logError, "file.failed", "filename", f.Name, "code", f.ErrorCode))
		} else {
			pending++
		}
	}
	status := taskPending
	if pending == 0 {
		status = taskDone
		logs = append(logs, blog(logInfo, "batch.finished", "success", 0, "dup", 0, "fail", failed))
	}
	err = r.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO resume_import_tasks (task_id, status, total, done, fail_count, logs, operator_user_id, operator_name, operator_scope,
				job_id, job_title, to_pool, reserve_reason, reserve_direction, finished_at)
			VALUES ($1,$2::varchar,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14, CASE WHEN $2 = 'done' THEN now() END)`,
			id, status, len(b.Files), failed, failed, logsJSON(logs), b.OperatorID, cut(b.OperatorName, 64), scope,
			b.JobID, b.JobTitle, b.ToPool, b.ReserveReason, b.ReserveDirection); err != nil {
			return fmt.Errorf("insert import task: %w", err)
		}
		for i, f := range b.Files {
			st := filePending
			if f.ErrorCode != "" {
				st = fileFailed
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO resume_import_task_files (task_id, seq, filename, file_key, file_size, status, error_code)
				VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, i+1, f.Name, f.Key, f.Size, st, nullable(f.ErrorCode)); err != nil {
				return fmt.Errorf("insert import file: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// PurgeOldBatches deletes the tasks that finished more than batchTaskTTL ago, and returns the storage keys of
// their files that no candidate refers to (the duplicates and the failures), which the caller deletes.
func (r *Repository) PurgeOldBatches(ctx context.Context) ([]string, error) {
	var keys []string
	err := r.InTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT f.file_key FROM resume_import_task_files f JOIN resume_import_tasks t ON t.task_id = f.task_id
			WHERE t.status IN ('done','error') AND t.finished_at < now() - make_interval(secs => $1)
			  AND f.file_key <> '' AND (f.status IN ('dup','failed') OR f.candidate_id IS NULL)`, batchTaskTTL.Seconds())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				return err
			}
			keys = append(keys, k)
		}
		rows.Close()
		_, err = tx.Exec(ctx, `
			DELETE FROM resume_import_tasks WHERE status IN ('done','error') AND finished_at < now() - make_interval(secs => $1)`, batchTaskTTL.Seconds())
		return err
	})
	return keys, err
}

// ---------------------------------------------------------------- claiming files

// batchFile is a file a worker has claimed.
type batchFile struct {
	ID       int
	Seq      int
	TaskID   string
	Filename string
	Key      string
	Size     int64
	Attempts int
}

// ClaimBatchFile takes the next file that may be worked on and leases it. Of the files of a task only the first
// that is not finished is eligible (so the files of a task go in order, one at a time); tasks do not wait for each
// other. nil when there is none.
func (r *Repository) ClaimBatchFile(ctx context.Context) (*batchFile, error) {
	f := &batchFile{}
	err := r.pool.QueryRow(ctx, `
		UPDATE resume_import_task_files SET status = 'running', lease_until = now() + make_interval(secs => $1),
			attempts = attempts + 1, updated_at = now()
		WHERE id = (
			SELECT f.id FROM resume_import_task_files f
			WHERE (f.status = 'pending' OR (f.status = 'running' AND f.lease_until < now()))
			  AND NOT EXISTS (SELECT 1 FROM resume_import_task_files p
			                  WHERE p.task_id = f.task_id AND p.seq < f.seq AND p.status IN ('pending','running'))
			ORDER BY f.id
			LIMIT 1
			FOR UPDATE SKIP LOCKED)
		RETURNING id, seq, task_id, filename, file_key, file_size, attempts`, leaseSeconds()).
		Scan(&f.ID, &f.Seq, &f.TaskID, &f.Filename, &f.Key, &f.Size, &f.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim batch file: %w", err)
	}
	return f, nil
}

// RenewBatchFileLease extends the lease of the claim with this attempt number.
func (r *Repository) RenewBatchFileLease(ctx context.Context, f *batchFile) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE resume_import_task_files SET lease_until = now() + make_interval(secs => $3)
		WHERE id = $1 AND status = 'running' AND attempts = $2`, f.ID, f.Attempts, leaseSeconds())
	return tag.RowsAffected() == 1, err
}

// ReleaseBatchFile gives a claimed file back (a worker shutting down): it is pending again and the claim does
// not count.
func (r *Repository) ReleaseBatchFile(ctx context.Context, f *batchFile) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE resume_import_task_files SET status = 'pending', lease_until = NULL, attempts = GREATEST(attempts - 1, 0), updated_at = now()
		WHERE id = $1 AND status = 'running' AND attempts = $2`, f.ID, f.Attempts)
	return err
}

// batchTask is what a worker needs to know about the task of a file.
type batchTask struct {
	ID               string
	Status           string
	Total            int
	JobID            *int
	JobTitle         *string
	ToPool           bool
	ReserveReason    *string
	ReserveDirection *string
	OperatorID       string
	OperatorName     string
	Owner            datascope.Owner
}

// LoadBatchTask reads the task.
func (r *Repository) LoadBatchTask(ctx context.Context, taskID string) (*batchTask, error) {
	t := &batchTask{ID: taskID}
	var scope []byte
	err := r.pool.QueryRow(ctx, `
		SELECT status, total, job_id, job_title, to_pool, reserve_reason, reserve_direction, operator_user_id, operator_name, operator_scope
		FROM resume_import_tasks WHERE task_id = $1`, taskID).
		Scan(&t.Status, &t.Total, &t.JobID, &t.JobTitle, &t.ToPool, &t.ReserveReason, &t.ReserveDirection, &t.OperatorID, &t.OperatorName, &scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBatchTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	var snap scopeSnapshot
	// A scope that cannot be read is the narrowest one (the uploader's own candidates), never a wider one.
	if json.Unmarshal(scope, &snap) != nil || snap.Mode == "" {
		snap = scopeSnapshot{Mode: datascope.OwnerSelf, UserID: t.OperatorID}
	}
	t.Owner = snap.owner()
	return t, nil
}

// StartBatchTask flips a pending task to running and says whether it did (the first file of the task).
func (r *Repository) StartBatchTask(ctx context.Context, taskID string, logs ...BatchLog) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE resume_import_tasks SET status = 'running', updated_at = now(), `+logsSQL(2)+`
		WHERE task_id = $1 AND status = 'pending'`, taskID, logsJSON(logs))
	return tag.RowsAffected() == 1, err
}

// BatchProgress notes what a task is working on and adds log lines.
func (r *Repository) BatchProgress(ctx context.Context, taskID, currentFile string, logs ...BatchLog) error {
	_, err := r.pool.Exec(ctx, `UPDATE resume_import_tasks SET current_file = $2, updated_at = now(), `+logsSQL(3)+` WHERE task_id = $1`,
		taskID, cut(currentFile, 255), logsJSON(logs))
	return err
}

// errLeaseLost: the file is no longer this worker's claim (the lease ran out and another worker took it); what the
// worker did is thrown away.
var errLeaseLost = errors.New("batch file claim lost")

// FileOutcome is how a file ended.
type FileOutcome struct {
	Status      string // success | dup | failed
	CandidateID *int
	ErrorCode   string
	Logs        []BatchLog
	Result      *BatchResult
}

// FinishBatchFile records the end of a file inside tx: the file row, the task's counters (an atomic col = col + 1),
// the results and the log, and the end of the task when this was its last file. errLeaseLost when the claim is no
// longer the worker's, in which case the caller rolls back whatever else it did in tx.
func (r *Repository) FinishBatchFile(ctx context.Context, tx pgx.Tx, f *batchFile, o FileOutcome) error {
	tag, err := tx.Exec(ctx, `
		UPDATE resume_import_task_files SET status = $3, candidate_id = $4, error_code = $5, lease_until = NULL, updated_at = now()
		WHERE id = $1 AND status = 'running' AND attempts = $2`, f.ID, f.Attempts, o.Status, o.CandidateID, nullable(o.ErrorCode))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errLeaseLost
	}
	var results any
	if o.Result != nil {
		results = mustJSON([]BatchResult{*o.Result})
	} else {
		results = []byte(`[]`)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE resume_import_tasks SET done = done + 1,
			success_count = success_count + ($3 = 'success')::int, dup_count = dup_count + ($3 = 'dup')::int, fail_count = fail_count + ($3 = 'failed')::int,
			results = results || $4::jsonb, current_file = '', updated_at = now(), `+logsSQL(2)+`
		WHERE task_id = $1`, f.TaskID, logsJSON(o.Logs), o.Status, results); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM resume_import_task_files WHERE task_id = $1 AND status IN ('pending','running')`, f.TaskID).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return nil
	}
	var ok, dup, fail int
	if err := tx.QueryRow(ctx, `SELECT success_count, dup_count, fail_count FROM resume_import_tasks WHERE task_id = $1`, f.TaskID).Scan(&ok, &dup, &fail); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE resume_import_tasks SET status = 'done', finished_at = now(), current_file = '', updated_at = now(), `+logsSQL(2)+` WHERE task_id = $1`,
		f.TaskID, logsJSON([]BatchLog{blog(logInfo, "batch.finished", "success", ok, "dup", dup, "fail", fail)}))
	return err
}

// ExhaustedBatchFiles lists the files claimed maxAnalysisAttempts times whose lease has run out again (the
// workers that had them died): they are failed instead of being tried for ever.
func (r *Repository) ExhaustedBatchFiles(ctx context.Context) ([]*batchFile, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, seq, task_id, filename, file_key, file_size, attempts FROM resume_import_task_files
		WHERE status = 'running' AND lease_until < now() AND attempts >= $1`, maxAnalysisAttempts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*batchFile
	for rows.Next() {
		f := &batchFile{}
		if err := rows.Scan(&f.ID, &f.Seq, &f.TaskID, &f.Filename, &f.Key, &f.Size, &f.Attempts); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- reading a task

// BatchProgressView is the answer of the progress endpoint.
type BatchProgressView struct {
	TaskID        string        `json:"task_id"`
	Status        string        `json:"status"`
	Total         int           `json:"total"`
	Done          int           `json:"done"`
	SuccessCount  int           `json:"success_count"`
	DupCount      int           `json:"dup_count"`
	FailCount     int           `json:"fail_count"`
	CurrentFile   string        `json:"current_file"`
	Logs          []BatchLog    `json:"logs"`
	TopCandidates []BatchResult `json:"top_candidates"`
	Operator      string        `json:"operator"`
}

// GetBatchProgress reads a task. A task of somebody else is not found unless the reader is an administrator.
func (r *Repository) GetBatchProgress(ctx context.Context, taskID string, actor Actor) (*BatchProgressView, error) {
	v := &BatchProgressView{TaskID: taskID}
	var logs, results []byte
	var operatorID string
	err := r.pool.QueryRow(ctx, `
		SELECT status, total, done, success_count, dup_count, fail_count, COALESCE(current_file, ''), logs, results, operator_name, operator_user_id
		FROM resume_import_tasks WHERE task_id = $1`, taskID).
		Scan(&v.Status, &v.Total, &v.Done, &v.SuccessCount, &v.DupCount, &v.FailCount, &v.CurrentFile, &logs, &results, &v.Operator, &operatorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrBatchTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	if operatorID != actor.ID && !actor.IsAdmin {
		return nil, ErrBatchTaskNotFound
	}
	v.Logs = []BatchLog{}
	_ = json.Unmarshal(logs, &v.Logs)
	if n := len(v.Logs); n > batchLogsShown {
		v.Logs = v.Logs[n-batchLogsShown:]
	}
	var all []BatchResult
	_ = json.Unmarshal(results, &all)
	v.TopCandidates = topResults(all, 5)
	return v, nil
}

// topResults are the n results with the best scores (the earlier one first on a tie).
func topResults(all []BatchResult, n int) []BatchResult {
	out := append([]BatchResult{}, all...)
	// insertion order is the order of upload; a stable sort by score keeps it for equal scores
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Score > out[j-1].Score; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// GetJobForIntake reads what an analysis needs of a vacancy.
func (r *Repository) GetJobForIntake(ctx context.Context, id int) (title, jd string, err error) {
	err = r.pool.QueryRow(ctx, `SELECT title, job_description FROM job_vacancies WHERE id = $1`, id).Scan(&title, &jd)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrJobNotFound
	}
	return title, jd, err
}

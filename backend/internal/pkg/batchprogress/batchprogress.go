// Package batchprogress tracks progress of long-running background batch
// jobs (e.g. bulk resume import) in Redis, so status survives across backend
// instances/restarts within a bounded TTL. This replaces the single-process
// in-memory dict + threading.Lock pattern rims-bodao used, which doesn't
// survive a process restart and can't be shared across multiple backend
// instances behind a load balancer.
package batchprogress

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	keyPrefix = "batchprogress:"
	ttl       = time.Hour
	maxLogs   = 500
	trimLogs  = 400
)

// Status is the lifecycle state of a batch task.
type Status string

const (
	StatusPending Status = "pending"
	StatusRunning Status = "running"
	StatusDone    Status = "done"
	StatusError   Status = "error"
)

// Result is a per-item outcome recorded on success, surfaced in the task
// snapshot so the UI can show a summary table once the batch finishes.
type Result struct {
	CandidateID int      `json:"candidate_id"`
	Name        string   `json:"name"`
	Phone       string   `json:"phone"`
	Score       int      `json:"score"`
	Advantages  []string `json:"advantages"`
	JobTitle    string   `json:"job_title"`
}

// Task is a snapshot of a batch job's progress.
type Task struct {
	TaskID       string    `json:"task_id"`
	Status       Status    `json:"status"`
	Total        int       `json:"total"`
	Done         int       `json:"done"`
	SuccessCount int       `json:"success_count"`
	DupCount     int       `json:"dup_count"`
	FailCount    int       `json:"fail_count"`
	CurrentFile  string    `json:"current_file"`
	Logs         []string  `json:"logs"`
	Results      []Result  `json:"results"`
	Operator     string    `json:"operator"`
	CreatedAt    time.Time `json:"created_at"`
}

// Store persists Task snapshots in Redis. All mutating methods overwrite the
// whole snapshot with a fresh read-modify-write; callers should serialize
// updates to a single task through one goroutine (see the batch import
// pipeline's aggregator pattern) rather than mutating the same task
// concurrently from multiple goroutines.
type Store struct {
	client *redis.Client
}

func New(client *redis.Client) *Store {
	return &Store{client: client}
}

func (s *Store) key(taskID string) string {
	return keyPrefix + taskID
}

// Create initializes a new pending task and returns its snapshot.
func (s *Store) Create(ctx context.Context, taskID string, total int, operator string) (*Task, error) {
	task := &Task{
		TaskID:    taskID,
		Status:    StatusPending,
		Total:     total,
		Logs:      []string{},
		Results:   []Result{},
		Operator:  operator,
		CreatedAt: time.Now(),
	}
	if err := s.save(ctx, task); err != nil {
		return nil, err
	}
	return task, nil
}

// Get retrieves a task snapshot, or nil if it doesn't exist (expired or never created).
func (s *Store) Get(ctx context.Context, taskID string) (*Task, error) {
	data, err := s.client.Get(ctx, s.key(taskID)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get batch task: %w", err)
	}

	var task Task
	if err := json.Unmarshal(data, &task); err != nil {
		return nil, fmt.Errorf("failed to unmarshal batch task: %w", err)
	}
	return &task, nil
}

func (s *Store) save(ctx context.Context, task *Task) error {
	data, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("failed to marshal batch task: %w", err)
	}
	if err := s.client.Set(ctx, s.key(task.TaskID), data, ttl).Err(); err != nil {
		return fmt.Errorf("failed to save batch task: %w", err)
	}
	return nil
}

// Update applies mutate to the current snapshot and persists the result. It
// is not safe to call concurrently for the same taskID from multiple
// goroutines - the pipeline funnels all progress updates for a task through
// a single aggregator goroutine to avoid lost updates.
func (s *Store) Update(ctx context.Context, taskID string, mutate func(*Task)) error {
	task, err := s.Get(ctx, taskID)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("batch task %s not found", taskID)
	}

	mutate(task)

	if len(task.Logs) > maxLogs {
		task.Logs = task.Logs[len(task.Logs)-trimLogs:]
	}

	return s.save(ctx, task)
}

// AppendLog appends a timestamped log line to the task, matching
// rims-bodao's [HH:MM:SS] line-log UX shown in the batch import progress panel.
func (s *Store) AppendLog(ctx context.Context, taskID string, line string) error {
	return s.Update(ctx, taskID, func(t *Task) {
		t.Logs = append(t.Logs, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line))
	})
}

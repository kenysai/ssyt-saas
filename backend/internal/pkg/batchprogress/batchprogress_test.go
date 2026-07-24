package batchprogress

import (
	"context"
	"testing"

	"github.com/redis/go-redis/v9"
)

func newTestStore(t *testing.T) *Store {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379", DB: 15})
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("redis not available at localhost:6379: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return New(client)
}

func TestCreateAndGet(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	task, err := s.Create(ctx, "task-1", 5, "42")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if task.Status != StatusPending {
		t.Errorf("Status = %v, want %v", task.Status, StatusPending)
	}
	if task.Total != 5 {
		t.Errorf("Total = %d, want 5", task.Total)
	}

	got, err := s.Get(ctx, "task-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got == nil {
		t.Fatal("Get() returned nil, want task")
	}
	if got.Operator != "42" {
		t.Errorf("Operator = %q, want %q", got.Operator, "42")
	}
}

func TestGetNonExistent(t *testing.T) {
	s := newTestStore(t)
	got, err := s.Get(context.Background(), "does-not-exist")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != nil {
		t.Errorf("Get() = %+v, want nil", got)
	}
}

func TestUpdate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.Create(ctx, "task-2", 3, ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	err := s.Update(ctx, "task-2", func(t *Task) {
		t.Status = StatusRunning
		t.Done = 1
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	got, err := s.Get(ctx, "task-2")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Status != StatusRunning {
		t.Errorf("Status = %v, want %v", got.Status, StatusRunning)
	}
	if got.Done != 1 {
		t.Errorf("Done = %d, want 1", got.Done)
	}
}

func TestUpdateNonExistentErrors(t *testing.T) {
	s := newTestStore(t)
	err := s.Update(context.Background(), "does-not-exist", func(t *Task) {})
	if err == nil {
		t.Error("Update() on non-existent task expected error, got nil")
	}
}

func TestAppendLog(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.Create(ctx, "task-3", 1, ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := s.AppendLog(ctx, "task-3", "hello"); err != nil {
		t.Fatalf("AppendLog() error = %v", err)
	}

	got, err := s.Get(ctx, "task-3")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(got.Logs) != 1 {
		t.Fatalf("len(Logs) = %d, want 1", len(got.Logs))
	}
	if got.Logs[0][len(got.Logs[0])-5:] != "hello" {
		t.Errorf("Logs[0] = %q, want suffix %q", got.Logs[0], "hello")
	}
}

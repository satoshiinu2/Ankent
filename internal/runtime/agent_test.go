package runtime

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockExecutor struct {
	fail bool
	out  []byte
}

func (m *mockExecutor) Execute(ctx context.Context, task *Task) ([]byte, error) {
	if m.fail {
		return nil, errors.New("boom")
	}
	return m.out, nil
}

func TestAgentRunSuccess(t *testing.T) {
	agent := NewAgent("agent-1")
	agent.RegisterExecutor("echo", &mockExecutor{out: []byte("result")})

	task := NewTask("t1", "echo", 0, []byte("hello"))
	updated, err := agent.Run(context.Background(), task)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if updated.Status != TaskStatusCompleted {
		t.Errorf("status = %q, want %q", updated.Status, TaskStatusCompleted)
	}
	if string(updated.Result) != "result" {
		t.Errorf("result = %q, want %q", string(updated.Result), "result")
	}
}

func TestAgentRunFailure(t *testing.T) {
	agent := NewAgent("agent-1")
	agent.RegisterExecutor("echo", &mockExecutor{fail: true})

	task := NewTask("t1", "echo", 0, []byte("hello"))
	updated, err := agent.Run(context.Background(), task)
	if err == nil {
		t.Fatal("expected error from failing executor")
	}
	if updated.Status != TaskStatusFailed {
		t.Errorf("status = %q, want %q", updated.Status, TaskStatusFailed)
	}
	if updated.Error == "" {
		t.Error("error message should be stored")
	}
}

func TestAgentRunNoExecutor(t *testing.T) {
	agent := NewAgent("agent-1")
	task := NewTask("t1", "unknown", 0, []byte("x"))
	if _, err := agent.Run(context.Background(), task); !errors.Is(err, ErrExecutorNotFound) {
		t.Errorf("expected ErrExecutorNotFound, got %v", err)
	}
}

func TestAgentRunNotPending(t *testing.T) {
	agent := NewAgent("agent-1")
	task := NewTask("t1", "echo", 0, []byte("hello"))
	task.Transition(TaskStatusCompleted)
	if _, err := agent.Run(context.Background(), task); err == nil {
		t.Fatal("expected error running non-pending task")
	}
}

func TestAgentContextCancellation(t *testing.T) {
	agent := NewAgent("agent-1")
	agent.RegisterExecutor("slow", &slowExecutor{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	task := NewTask("t1", "slow", 0, []byte("x"))
	if _, err := agent.Run(ctx, task); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

type slowExecutor struct{}

func (s *slowExecutor) Execute(ctx context.Context, task *Task) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Hour):
		return nil, nil
	}
}

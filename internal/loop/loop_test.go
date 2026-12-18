package loop

import (
	"context"
	"errors"
	"testing"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// echoExecutor is a test executor that returns the payload as the result.
type echoExecutor struct{}

func (e *echoExecutor) Execute(ctx context.Context, task *runtime.Task) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	out := make([]byte, len(task.Payload))
	copy(out, task.Payload)
	return out, nil
}

// failingExecutor always returns an error.
type failingExecutor struct{}

func (e *failingExecutor) Execute(ctx context.Context, task *runtime.Task) ([]byte, error) {
	return nil, errors.New("boom")
}

func newRuntimeWithExecutor(t *testing.T) (*runtime.Runtime, *runtime.Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := runtime.NewStore(dir + "/test.db")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	rt := runtime.NewRuntime(store)
	agent := runtime.NewAgent("agent-1")
	agent.RegisterExecutor("echo", &echoExecutor{})
	rt.RegisterAgent(agent)
	return rt, store
}

func TestLoopTickNoPending(t *testing.T) {
	rt, _ := newRuntimeWithExecutor(t)
	l := NewLoop(rt, 0)
	n, err := l.Tick(context.Background())
	if err != nil {
		t.Fatalf("tick: %v", err)
	}
	if n != 0 {
		t.Errorf("executed = %d, want 0", n)
	}
}

func TestLoopTickExecutesPendingTask(t *testing.T) {
	rt, store := newRuntimeWithExecutor(t)
	task := runtime.NewTask("t1", "echo", 1, []byte("ping"))
	if err := store.Insert(task); err != nil {
		t.Fatalf("insert: %v", err)
	}

	l := NewLoop(rt, 0)
	n, err := l.Tick(context.Background())
	if err != nil {
		t.Fatalf("tick: %v", err)
	}
	if n != 1 {
		t.Errorf("executed = %d, want 1", n)
	}

	got, err := store.Get("t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != runtime.TaskStatusCompleted {
		t.Errorf("status = %q, want %q", got.Status, runtime.TaskStatusCompleted)
	}
	if string(got.Result) != "ping" {
		t.Errorf("result = %q, want %q", string(got.Result), "ping")
	}
}

func TestLoopTickContextCancelled(t *testing.T) {
	rt, store := newRuntimeWithExecutor(t)
	task := runtime.NewTask("t1", "echo", 1, []byte("ping"))
	if err := store.Insert(task); err != nil {
		t.Fatalf("insert: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l := NewLoop(rt, 0)
	if _, err := l.Tick(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("tick err = %v, want context.Canceled", err)
	}
	// Task should not have been executed since ctx was already cancelled.
	got, err := store.Get("t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != runtime.TaskStatusPending {
		t.Errorf("status = %q, want %q", got.Status, runtime.TaskStatusPending)
	}
}

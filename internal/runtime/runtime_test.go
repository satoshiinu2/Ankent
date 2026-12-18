package runtime

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRuntimeRunTaskEndToEnd(t *testing.T) {
	store, _ := tempStore(t)
	rt := NewRuntime(store)
	agent := NewAgent("agent-1")
	agent.RegisterExecutor("echo", &mockExecutor{out: []byte("done")})
	rt.RegisterAgent(agent)

	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := rt.store.Insert(task); err != nil {
		t.Fatal(err)
	}

	updated, err := rt.RunTask(context.Background(), task)
	if err != nil {
		t.Fatalf("run task: %v", err)
	}
	if updated.Status != TaskStatusCompleted {
		t.Errorf("status = %q, want %q", updated.Status, TaskStatusCompleted)
	}
	if string(updated.Result) != "done" {
		t.Errorf("result = %q, want %q", string(updated.Result), "done")
	}

	// Confirm persistence
	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusCompleted || string(got.Result) != "done" {
		t.Errorf("task not persisted correctly: status=%q result=%q", got.Status, string(got.Result))
	}
}

func TestRuntimeRunTaskRecoversAfterRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "restart.db")

	// First runtime instance: create and complete a task.
	store1, err := NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	rt1 := NewRuntime(store1)
	agent := NewAgent("agent-1")
	agent.RegisterExecutor("echo", &mockExecutor{out: []byte("done")})
	rt1.RegisterAgent(agent)

	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := rt1.store.Insert(task); err != nil {
		t.Fatal(err)
	}
	if _, err := rt1.RunTask(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if err := store1.Close(); err != nil {
		t.Fatal(err)
	}

	// Second runtime instance: reopen same DB, task should be recovered as completed.
	store2, err := NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	rt2 := NewRuntime(store2)
	defer store2.Close()

	got, err := rt2.store.Get("t1")
	if err != nil {
		t.Fatalf("recover task: %v", err)
	}
	if got.Status != TaskStatusCompleted {
		t.Errorf("recovered status = %q, want %q", got.Status, TaskStatusCompleted)
	}
	if string(got.Result) != "done" {
		t.Errorf("recovered result = %q, want %q", string(got.Result), "done")
	}
}

func TestRuntimeNoExecutorFailsTask(t *testing.T) {
	store, _ := tempStore(t)
	rt := NewRuntime(store)

	task := NewTask("t1", "unregistered", 0, []byte("x"))
	if err := rt.store.Insert(task); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.RunTask(context.Background(), task); err == nil {
		t.Fatal("expected error when no executor is registered")
	}
	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusFailed {
		t.Errorf("status = %q, want %q", got.Status, TaskStatusFailed)
	}
}

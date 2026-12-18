package runtime

import (
	"context"
	"testing"
)

func TestCoordinatorCreateTask(t *testing.T) {
	store, _ := tempStore(t)
	rt := NewRuntime(store)
	coord := NewCoordinator("coord-1", rt)

	task, err := coord.CreateTask(context.Background(), "echo", 5, []byte("hello"))
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if coord.ID() != "coord-1" {
		t.Errorf("id = %q, want %q", coord.ID(), "coord-1")
	}
	if task.Status != TaskStatusPending {
		t.Errorf("status = %q, want %q", task.Status, TaskStatusPending)
	}
	if task.Type != "echo" {
		t.Errorf("type = %q, want %q", task.Type, "echo")
	}
	if task.Priority != 5 {
		t.Errorf("priority = %d, want %d", task.Priority, 5)
	}
	if string(task.Payload) != "hello" {
		t.Errorf("payload = %q, want %q", string(task.Payload), "hello")
	}

	// Confirm it's actually persisted
	got, err := store.Get(task.ID)
	if err != nil {
		t.Fatalf("get persisted task: %v", err)
	}
	if got.ID != task.ID {
		t.Errorf("persisted id = %q, want %q", got.ID, task.ID)
	}
}

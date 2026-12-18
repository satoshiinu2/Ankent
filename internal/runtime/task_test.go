package runtime

import (
	"testing"
)

func TestTaskTransitionValid(t *testing.T) {
	task := NewTask("t1", "echo", 0, []byte("hello"))
	if task.Status != TaskStatusPending {
		t.Fatalf("expected pending, got %s", task.Status)
	}

	if err := task.Transition(TaskStatusRunning); err != nil {
		t.Fatalf("pending->running: %v", err)
	}
	if task.Status != TaskStatusRunning {
		t.Fatalf("expected running, got %s", task.Status)
	}

	if err := task.Transition(TaskStatusCompleted); err != nil {
		t.Fatalf("running->completed: %v", err)
	}
	if task.Status != TaskStatusCompleted {
		t.Fatalf("expected completed, got %s", task.Status)
	}
}

func TestTaskTransitionInvalid(t *testing.T) {
	task := NewTask("t1", "echo", 0, []byte("hello"))
	// pending -> running -> completed, then completed -> running is not allowed
	if err := task.Transition(TaskStatusRunning); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := task.Transition(TaskStatusCompleted); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := task.Transition(TaskStatusRunning); err == nil {
		t.Fatal("expected error for completed->running")
	}
}

func TestTaskCannotTransitionTwiceToSameTerminal(t *testing.T) {
	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := task.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := task.Transition(TaskStatusFailed); err != nil {
		t.Fatal(err)
	}
	// failed -> anything is invalid
	if err := task.Transition(TaskStatusCompleted); err == nil {
		t.Fatal("expected error for failed->completed")
	}
}

func TestTaskTerminalStates(t *testing.T) {
	cases := []struct {
		status TaskStatus
		want   bool
	}{
		{TaskStatusPending, false},
		{TaskStatusRunning, false},
		{TaskStatusCompleted, true},
		{TaskStatusFailed, true},
		{TaskStatusCancelled, true},
	}
	for _, c := range cases {
		task := &Task{Status: c.status}
		if got := task.IsTerminal(); got != c.want {
			t.Errorf("status %s: IsTerminal = %v, want %v", c.status, got, c.want)
		}
	}
}

func TestCanTransition(t *testing.T) {
	if !CanTransition(TaskStatusPending, TaskStatusRunning) {
		t.Error("pending->running should be valid")
	}
	if CanTransition(TaskStatusPending, TaskStatusCompleted) {
		t.Error("pending->completed should be invalid")
	}
	if CanTransition(TaskStatusCompleted, TaskStatusRunning) {
		t.Error("completed->running should be invalid")
	}
}

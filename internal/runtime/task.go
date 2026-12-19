package runtime

import (
	"errors"
	"fmt"
	"time"
)

// TaskStatus represents the lifecycle state of a task.
type TaskStatus string

const (
	// TaskStatusPending means the task has been created but not yet picked up.
	TaskStatusPending TaskStatus = "pending"
	// TaskStatusRunning means an agent is currently executing the task.
	TaskStatusRunning TaskStatus = "running"
	// TaskStatusCompleted means the task finished successfully.
	TaskStatusCompleted TaskStatus = "completed"
	// TaskStatusFailed means the task execution failed.
	TaskStatusFailed TaskStatus = "failed"
	// TaskStatusCancelled means the task was cancelled before completion.
	TaskStatusCancelled TaskStatus = "cancelled"
)

// Task is the unit of work in Ankent. It carries everything an agent needs
// to execute a piece of work and the place where the result is stored.
type Task struct {
	ID        string     `json:"id"`
	Type      string     `json:"type"`
	Status    TaskStatus `json:"status"`
	Priority  int        `json:"priority"`
	Payload   []byte     `json:"payload"`
	Result    []byte     `json:"result,omitempty"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// NewTask creates a new pending task. Higher priority values are executed
// before lower ones when the runtime dispatches pending tasks.
func NewTask(id, taskType string, priority int, payload []byte) *Task {
	now := time.Now()
	return &Task{
		ID:        id,
		Type:      taskType,
		Status:    TaskStatusPending,
		Priority:  priority,
		Payload:   payload,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// ValidTransitions defines the allowed status transitions for a task.
var ValidTransitions = map[TaskStatus][]TaskStatus{
	TaskStatusPending:   {TaskStatusRunning, TaskStatusCancelled, TaskStatusFailed},
	TaskStatusRunning:   {TaskStatusCompleted, TaskStatusFailed, TaskStatusCancelled},
	TaskStatusCompleted: {},
	TaskStatusFailed:    {},
	TaskStatusCancelled: {},
}

// CanTransition reports whether moving from fromStatus to toStatus is allowed.
func CanTransition(fromStatus, toStatus TaskStatus) bool {
	allowed, ok := ValidTransitions[fromStatus]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == toStatus {
			return true
		}
	}
	return false
}

// Transition validates and applies a status transition, returning an error if
// the transition is not permitted. It updates UpdatedAt to the current time.
func (t *Task) Transition(toStatus TaskStatus) error {
	if !CanTransition(t.Status, toStatus) {
		return fmt.Errorf("invalid task transition: %s -> %s", t.Status, toStatus)
	}
	t.Status = toStatus
	t.UpdatedAt = time.Now()
	return nil
}

// IsTerminal reports whether the task is in a terminal state.
func (t *Task) IsTerminal() bool {
	return t.Status == TaskStatusCompleted || t.Status == TaskStatusFailed || t.Status == TaskStatusCancelled
}

// ErrTaskNotFound is returned when a task does not exist in the store.
var ErrTaskNotFound = errors.New("task not found")

// Permission strings for fine-grained access control.
const (
	PermFileRead    = "file_read"
	PermFileWrite   = "file_write"
	PermFileDelete  = "file_delete"
	PermProcessExec = "process_exec"
	PermNetwork     = "network"
)

// NextID produces a simple unique task identifier.
func NextID() string {
	return fmt.Sprintf("id-%d", time.Now().UnixNano())
}

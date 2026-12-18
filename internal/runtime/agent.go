package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

// Executor performs the actual work of a task. Implementations must be safe
// for concurrent use and must not mutate persistent state directly; they
// return a result (and optional error) which the runtime persists.
type Executor interface {
	// Execute runs the task and returns the output payload. A non-nil error
	// marks the task as failed with the error message stored.
	Execute(ctx context.Context, task *Task) ([]byte, error)
}

// ErrExecutorNotFound is returned when no executor is registered for a task type.
var ErrExecutorNotFound = errors.New("executor not found")

// Agent is a persistent worker that picks up and executes tasks.
type Agent struct {
	id        string
	executors map[string]Executor
	log       *slog.Logger
	mu        sync.RWMutex
}

// NewAgent creates an agent with the given ID.
func NewAgent(id string) *Agent {
	return &Agent{
		id:        id,
		executors: make(map[string]Executor),
		log:       slog.Default(),
	}
}

// ID returns the agent's identifier.
func (a *Agent) ID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.id
}

// RegisterExecutor binds an executor to a task type. An agent can only run
// tasks whose type has a registered executor.
func (a *Agent) RegisterExecutor(taskType string, ex Executor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.executors[taskType] = ex
	a.log.Info("executor registered", "agent", a.id, "type", taskType)
}

// Run executes a single task: it validates the transition to running, calls
// the registered executor, and returns the updated task with the result or
// error applied. The caller is responsible for persisting the result.
func (a *Agent) Run(ctx context.Context, task *Task) (*Task, error) {
	if task.Status != TaskStatusPending {
		return nil, fmt.Errorf("task %s is not pending (status: %s)", task.ID, task.Status)
	}

	ex, ok := a.executorFor(task.Type)
	if !ok {
		return nil, fmt.Errorf("%w: %s (agent %s)", ErrExecutorNotFound, task.Type, a.id)
	}

	// Mark the task as running before execution.
	if err := task.Transition(TaskStatusRunning); err != nil {
		return nil, err
	}

	result, err := ex.Execute(ctx, task)
	// Context cancellation takes precedence: the task was interrupted, not
	// failed. Leave it running so it can be recovered/reclaimed later.
	if ctx.Err() != nil {
		return task, ctx.Err()
	}
	if err != nil {
		if tErr := task.Transition(TaskStatusFailed); tErr != nil {
			return nil, tErr
		}
		task.Error = err.Error()
		a.log.Error("task failed", "id", task.ID, "type", task.Type, "error", err)
		return task, err
	}
	if err := task.Transition(TaskStatusCompleted); err != nil {
		return nil, err
	}
	task.Result = result
	a.log.Info("task completed", "id", task.ID, "type", task.Type)
	return task, nil
}

func (a *Agent) executorFor(taskType string) (Executor, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	ex, ok := a.executors[taskType]
	return ex, ok
}

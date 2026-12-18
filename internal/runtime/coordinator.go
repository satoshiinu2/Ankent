package runtime

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Coordinator creates tasks and hands them to the runtime for execution and
// persistence. It does not execute tasks itself.
type Coordinator struct {
	id      string
	runtime *Runtime
	log     *slog.Logger
}

// NewCoordinator creates a coordinator bound to the given runtime.
func NewCoordinator(id string, rt *Runtime) *Coordinator {
	return &Coordinator{
		id:      id,
		runtime: rt,
		log:     slog.Default(),
	}
}

// ID returns the coordinator's identifier.
func (c *Coordinator) ID() string {
	return c.id
}

// CreateTask creates a new pending task and persists it through the runtime.
// Higher priority tasks are dispatched before lower priority ones. The task is
// returned with its assigned status and timestamps.
func (c *Coordinator) CreateTask(ctx context.Context, taskType string, priority int, payload []byte) (*Task, error) {
	task := NewTask(nextID(), taskType, priority, payload)
	if err := c.runtime.store.Insert(task); err != nil {
		return nil, fmt.Errorf("coordinator create task: %w", err)
	}
	c.log.Info("task created", "id", task.ID, "type", task.Type, "priority", task.Priority, "coordinator", c.id)
	return task, nil
}

// nextID produces a simple unique task identifier.
func nextID() string {
	return fmt.Sprintf("task-%d", time.Now().UnixNano())
}

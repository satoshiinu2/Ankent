package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

// Runtime is the core of Ankent. It owns the persistent store, tracks
// registered agents and their executors, and drives task execution from
// pending state through to completion or failure.
type Runtime struct {
	store  *Store
	agents map[string]*Agent
	mu     sync.RWMutex
	log    *slog.Logger
}

// NewRuntime creates a runtime backed by the given store.
func NewRuntime(store *Store) *Runtime {
	return &Runtime{
		store:  store,
		agents: make(map[string]*Agent),
		log:    slog.Default(),
	}
}

// Store returns the underlying persistent store.
func (r *Runtime) Store() *Store {
	return r.store
}

// RegisterAgent adds an agent to the runtime so it can receive and execute tasks.
func (r *Runtime) RegisterAgent(agent *Agent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[agent.ID()] = agent
	r.log.Info("agent registered", "id", agent.ID())
}

// GetAgent returns the agent with the given ID, or nil if not registered.
func (r *Runtime) GetAgent(id string) *Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.agents[id]
}

// RunTask executes a single pending task using the best-fit registered agent.
// It persists the task after each state transition so the state survives
// restarts. Returns the final persisted task.
func (r *Runtime) RunTask(ctx context.Context, task *Task) (*Task, error) {
	if task.Status != TaskStatusPending {
		return nil, fmt.Errorf("task %s is not pending (status: %s)", task.ID, task.Status)
	}

	r.mu.RLock()
	var chosen *Agent
	for _, a := range r.agents {
		if ex, ok := a.executorFor(task.Type); ok && ex != nil {
			chosen = a
			break
		}
	}
	r.mu.RUnlock()

	if chosen == nil {
		if err := task.Transition(TaskStatusFailed); err != nil {
			return nil, err
		}
		task.Error = fmt.Sprintf("no agent registered for task type %s", task.Type)
		if err := r.store.Update(task); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("no agent for task type %s", task.Type)
	}

	updated, err := chosen.Run(ctx, task)
	if err != nil {
		// Run handles its own transitions; persist whatever state resulted.
		if perr := r.store.Update(updated); perr != nil {
			return nil, perr
		}
		return updated, err
	}

	if err := r.store.Update(updated); err != nil {
		return nil, err
	}
	return updated, nil
}

// ListPending returns all tasks in pending state, in creation order.
func (r *Runtime) ListPending() ([]*Task, error) {
	return r.store.List(TaskStatusPending)
}

// ErrRuntimeClosed is returned when operations are attempted on a closed runtime.
var ErrRuntimeClosed = errors.New("runtime closed")

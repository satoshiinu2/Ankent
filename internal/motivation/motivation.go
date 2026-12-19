// Package motivation implements the motivation engine: interests, curiosity,
// self-formed goals, and autonomous activity triggers.
//
// The motivation engine determines when Ankent should act autonomously based on
// internal state (goals, interests, curiosity) rather than only responding to
// user input.
package motivation

import (
	"fmt"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// Engine manages goals, interests, and autonomy triggers.
type Engine struct {
	store *runtime.Store
}

// NewEngine creates a motivation engine.
func NewEngine(store *runtime.Store) *Engine {
	return &Engine{store: store}
}

// Goal represents a self-formed goal.
type Goal struct {
	ID          string
	Description string
	Status      string
	Priority    int
	Source      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// CreateGoal creates a new self-formed goal.
func (e *Engine) CreateGoal(description, source string, priority int) (*runtime.Goal, error) {
	goal := runtime.NewGoal(runtime.NextID(), description, source, priority)
	if err := e.store.InsertGoal(goal); err != nil {
		return nil, fmt.Errorf("insert goal: %w", err)
	}
	return goal, nil
}

// ListActiveGoals returns all active goals.
func (e *Engine) ListActiveGoals() ([]*runtime.Goal, error) {
	return e.store.ListActiveGoals()
}

// CompleteGoal marks a goal as completed.
func (e *Engine) CompleteGoal(id string) error {
	goal, err := e.store.GetGoal(id)
	if err != nil {
		return fmt.Errorf("get goal: %w", err)
	}
	now := time.Now()
	goal.Status = "completed"
	goal.UpdatedAt = now
	goal.CompletedAt = &now
	if err := e.store.UpdateGoal(goal); err != nil {
		return fmt.Errorf("update goal: %w", err)
	}
	return nil
}

// AbandonGoal marks a goal as abandoned.
func (e *Engine) AbandonGoal(id string) error {
	goal, err := e.store.GetGoal(id)
	if err != nil {
		return fmt.Errorf("get goal: %w", err)
	}
	goal.Status = "abandoned"
	goal.UpdatedAt = time.Now()
	if err := e.store.UpdateGoal(goal); err != nil {
		return fmt.Errorf("update goal: %w", err)
	}
	return nil
}

// ShouldTriggerAutonomous checks whether an autonomous activity should be
// triggered based on the current state.
func (e *Engine) ShouldTriggerAutonomous() (bool, string, error) {
	goals, err := e.store.ListActiveGoals()
	if err != nil {
		return false, "", fmt.Errorf("list active goals: %w", err)
	}

	if len(goals) > 0 {
		// If there are active goals, consider autonomous work on the highest
		// priority one.
		return true, "goal_pursuit", nil
	}

	return false, "", nil
}

// NewID is an alias for runtime.NextID.
func NewID() string {
	return runtime.NextID()
}

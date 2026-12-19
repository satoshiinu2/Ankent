package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// Goal represents a self-formed goal.
type Goal struct {
	ID          string
	Description string
	Status      string // "active", "completed", "abandoned", "paused"
	Priority    int
	Source      string // "curiosity", "issue", "user_request"
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// NewGoal creates a new active goal.
func NewGoal(id, description, source string, priority int) *Goal {
	now := time.Now()
	return &Goal{
		ID:          id,
		Description: description,
		Status:      "active",
		Priority:    priority,
		Source:      source,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// InsertGoal persists a new goal.
func (s *Store) InsertGoal(goal *Goal) error {
	const q = `INSERT INTO goals (id, description, status, priority, source, created_at, updated_at, completed_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	var completedAt interface{}
	if goal.CompletedAt != nil {
		completedAt = goal.CompletedAt.Format(time.RFC3339Nano)
	}
	_, err := s.db.Exec(q, goal.ID, goal.Description, goal.Status, goal.Priority, goal.Source,
		goal.CreatedAt.Format(time.RFC3339Nano), goal.UpdatedAt.Format(time.RFC3339Nano), completedAt)
	if err != nil {
		return fmt.Errorf("insert goal %s: %w", goal.ID, err)
	}
	return nil
}

// GetGoal loads a goal by ID.
func (s *Store) GetGoal(id string) (*Goal, error) {
	const q = `SELECT id, description, status, priority, source, created_at, updated_at, completed_at
	           FROM goals WHERE id = ?`
	goal := &Goal{}
	var createdAt, updatedAt string
	var completedAt sql.NullString
	if err := s.db.QueryRow(q, id).Scan(&goal.ID, &goal.Description, &goal.Status, &goal.Priority,
		&goal.Source, &createdAt, &updatedAt, &completedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query goal %s: %w", id, err)
	}
	var err error
	goal.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for goal %s: %w", id, err)
	}
	goal.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at for goal %s: %w", id, err)
	}
	if completedAt.Valid {
		t, perr := time.Parse(time.RFC3339Nano, completedAt.String)
		if perr != nil {
			return nil, fmt.Errorf("parse completed_at for goal %s: %w", id, perr)
		}
		goal.CompletedAt = &t
	}
	return goal, nil
}

// UpdateGoal persists changes to an existing goal.
func (s *Store) UpdateGoal(goal *Goal) error {
	const q = `UPDATE goals SET description = ?, status = ?, priority = ?, source = ?,
	           updated_at = ?, completed_at = ? WHERE id = ?`
	var completedAt interface{}
	if goal.CompletedAt != nil {
		completedAt = goal.CompletedAt.Format(time.RFC3339Nano)
	}
	_, err := s.db.Exec(q, goal.Description, goal.Status, goal.Priority, goal.Source,
		goal.UpdatedAt.Format(time.RFC3339Nano), completedAt, goal.ID)
	if err != nil {
		return fmt.Errorf("update goal %s: %w", goal.ID, err)
	}
	return nil
}

// ListGoals returns all goals ordered by priority descending then created_at.
func (s *Store) ListGoals() ([]*Goal, error) {
	rows, err := s.db.Query(`SELECT id, description, status, priority, source, created_at, updated_at, completed_at
	                         FROM goals ORDER BY priority DESC, created_at`)
	if err != nil {
		return nil, fmt.Errorf("query goals: %w", err)
	}
	defer rows.Close()

	var goals []*Goal
	for rows.Next() {
		goal := &Goal{}
		var createdAt, updatedAt string
		var completedAt sql.NullString
		if err := rows.Scan(&goal.ID, &goal.Description, &goal.Status, &goal.Priority,
			&goal.Source, &createdAt, &updatedAt, &completedAt); err != nil {
			return nil, fmt.Errorf("scan goal: %w", err)
		}
		var parseErr error
		goal.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		goal.UpdatedAt, parseErr = time.Parse(time.RFC3339Nano, updatedAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse updated_at: %w", parseErr)
		}
		if completedAt.Valid {
			t, perr := time.Parse(time.RFC3339Nano, completedAt.String)
			if perr != nil {
				return nil, fmt.Errorf("parse completed_at: %w", perr)
			}
			goal.CompletedAt = &t
		}
		goals = append(goals, goal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate goals: %w", err)
	}
	return goals, nil
}

// ListActiveGoals returns all active goals.
func (s *Store) ListActiveGoals() ([]*Goal, error) {
	rows, err := s.db.Query(`SELECT id, description, status, priority, source, created_at, updated_at, completed_at
	                         FROM goals WHERE status = 'active' ORDER BY priority DESC, created_at`)
	if err != nil {
		return nil, fmt.Errorf("query active goals: %w", err)
	}
	defer rows.Close()

	var goals []*Goal
	for rows.Next() {
		goal := &Goal{}
		var createdAt, updatedAt string
		var completedAt sql.NullString
		if err := rows.Scan(&goal.ID, &goal.Description, &goal.Status, &goal.Priority,
			&goal.Source, &createdAt, &updatedAt, &completedAt); err != nil {
			return nil, fmt.Errorf("scan goal: %w", err)
		}
		var parseErr error
		goal.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		goal.UpdatedAt, parseErr = time.Parse(time.RFC3339Nano, updatedAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse updated_at: %w", parseErr)
		}
		if completedAt.Valid {
			t, perr := time.Parse(time.RFC3339Nano, completedAt.String)
			if perr != nil {
				return nil, fmt.Errorf("parse completed_at: %w", perr)
			}
			goal.CompletedAt = &t
		}
		goals = append(goals, goal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate goals: %w", err)
	}
	return goals, nil
}

// DeleteGoal removes a goal by ID.
func (s *Store) DeleteGoal(id string) error {
	const q = `DELETE FROM goals WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete goal %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

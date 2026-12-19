package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// AutonomousActivityResult represents the result of an autonomous activity.
type AutonomousActivityResult struct {
	ID          string
	TriggerType string // "interval", "goal_change", "issue", "user_input"
	Summary     string
	Details     string
	Status      string // "unread", "read"
	CreatedAt   time.Time
	ReadAt      *time.Time
}

// NewAutonomousActivityResult creates a new unread autonomous activity result.
func NewAutonomousActivityResult(id, triggerType, summary, details string) *AutonomousActivityResult {
	return &AutonomousActivityResult{
		ID:          id,
		TriggerType: triggerType,
		Summary:     summary,
		Details:     details,
		Status:      "unread",
		CreatedAt:   time.Now(),
	}
}

// InsertAutonomousActivityResult persists a new autonomous activity result.
func (s *Store) InsertAutonomousActivityResult(result *AutonomousActivityResult) error {
	const q = `INSERT INTO autonomous_activity_results (id, trigger_type, summary, details,
	           status, created_at, read_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?)`
	var readAt interface{}
	if result.ReadAt != nil {
		readAt = result.ReadAt.Format(time.RFC3339Nano)
	}
	_, err := s.db.Exec(q, result.ID, result.TriggerType, result.Summary, result.Details,
		result.Status, result.CreatedAt.Format(time.RFC3339Nano), readAt)
	if err != nil {
		return fmt.Errorf("insert autonomous activity result %s: %w", result.ID, err)
	}
	return nil
}

// GetAutonomousActivityResult loads a result by ID.
func (s *Store) GetAutonomousActivityResult(id string) (*AutonomousActivityResult, error) {
	const q = `SELECT id, trigger_type, summary, details, status, created_at, read_at
	           FROM autonomous_activity_results WHERE id = ?`
	result := &AutonomousActivityResult{}
	var createdAt string
	var readAt sql.NullString
	if err := s.db.QueryRow(q, id).Scan(&result.ID, &result.TriggerType, &result.Summary,
		&result.Details, &result.Status, &createdAt, &readAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query autonomous activity result %s: %w", id, err)
	}
	var err error
	result.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for autonomous activity result %s: %w", id, err)
	}
	if readAt.Valid {
		t, perr := time.Parse(time.RFC3339Nano, readAt.String)
		if perr != nil {
			return nil, fmt.Errorf("parse read_at for autonomous activity result %s: %w", id, perr)
		}
		result.ReadAt = &t
	}
	return result, nil
}

// ListAutonomousActivityResults returns results ordered by created_at descending.
// If unreadOnly is true, only unread results are returned.
func (s *Store) ListAutonomousActivityResults(unreadOnly bool, limit int) ([]*AutonomousActivityResult, error) {
	var rows *sql.Rows
	var err error
	if unreadOnly && limit > 0 {
		rows, err = s.db.Query(`SELECT id, trigger_type, summary, details, status, created_at, read_at
		                        FROM autonomous_activity_results WHERE status = 'unread'
		                        ORDER BY created_at DESC LIMIT ?`, limit)
	} else if unreadOnly {
		rows, err = s.db.Query(`SELECT id, trigger_type, summary, details, status, created_at, read_at
		                        FROM autonomous_activity_results WHERE status = 'unread'
		                        ORDER BY created_at DESC`)
	} else if limit > 0 {
		rows, err = s.db.Query(`SELECT id, trigger_type, summary, details, status, created_at, read_at
		                        FROM autonomous_activity_results ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, trigger_type, summary, details, status, created_at, read_at
		                        FROM autonomous_activity_results ORDER BY created_at DESC`)
	}
	if err != nil {
		return nil, fmt.Errorf("query autonomous activity results: %w", err)
	}
	defer rows.Close()

	var results []*AutonomousActivityResult
	for rows.Next() {
		result := &AutonomousActivityResult{}
		var createdAt string
		var readAt sql.NullString
		if err := rows.Scan(&result.ID, &result.TriggerType, &result.Summary, &result.Details,
			&result.Status, &createdAt, &readAt); err != nil {
			return nil, fmt.Errorf("scan autonomous activity result: %w", err)
		}
		var parseErr error
		result.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		if readAt.Valid {
			t, perr := time.Parse(time.RFC3339Nano, readAt.String)
			if perr != nil {
				return nil, fmt.Errorf("parse read_at: %w", perr)
			}
			result.ReadAt = &t
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate autonomous activity results: %w", err)
	}
	return results, nil
}

// MarkAutonomousActivityRead marks a result as read.
func (s *Store) MarkAutonomousActivityRead(id string) error {
	now := time.Now()
	const q = `UPDATE autonomous_activity_results SET status = 'read', read_at = ? WHERE id = ?`
	res, err := s.db.Exec(q, now.Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("mark autonomous activity result %s as read: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// CountUnreadAutonomousActivity returns the number of unread results.
func (s *Store) CountUnreadAutonomousActivity() (int, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM autonomous_activity_results WHERE status = 'unread'`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread autonomous activity: %w", err)
	}
	return count, nil
}

// DeleteAutonomousActivityResult removes a result by ID.
func (s *Store) DeleteAutonomousActivityResult(id string) error {
	const q = `DELETE FROM autonomous_activity_results WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete autonomous activity result %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

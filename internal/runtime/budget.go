package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// BudgetLimit represents a compute budget limit.
type BudgetLimit struct {
	ID          string
	Scope       string // "cycle", "day", "session"
	Metric      string // "api_calls", "tokens", "execution_seconds"
	LimitValue  int
	CurrentValue int
	ResetAt     time.Time
}

// NewBudgetLimit creates a new budget limit.
func NewBudgetLimit(id, scope, metric string, limitValue int, resetAt time.Time) *BudgetLimit {
	return &BudgetLimit{
		ID:          id,
		Scope:       scope,
		Metric:      metric,
		LimitValue:  limitValue,
		CurrentValue: 0,
		ResetAt:     resetAt,
	}
}

// InsertBudgetLimit persists a new budget limit.
func (s *Store) InsertBudgetLimit(limit *BudgetLimit) error {
	const q = `INSERT INTO budget_limits (id, scope, metric, limit_value, current_value, reset_at)
	           VALUES (?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, limit.ID, limit.Scope, limit.Metric, limit.LimitValue,
		limit.CurrentValue, limit.ResetAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert budget limit %s: %w", limit.ID, err)
	}
	return nil
}

// GetBudgetLimit loads a budget limit by ID.
func (s *Store) GetBudgetLimit(id string) (*BudgetLimit, error) {
	const q = `SELECT id, scope, metric, limit_value, current_value, reset_at
	           FROM budget_limits WHERE id = ?`
	limit := &BudgetLimit{}
	var resetAt string
	if err := s.db.QueryRow(q, id).Scan(&limit.ID, &limit.Scope, &limit.Metric, &limit.LimitValue,
		&limit.CurrentValue, &resetAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query budget limit %s: %w", id, err)
	}
	var err error
	limit.ResetAt, err = time.Parse(time.RFC3339Nano, resetAt)
	if err != nil {
		return nil, fmt.Errorf("parse reset_at for budget limit %s: %w", id, err)
	}
	return limit, nil
}

// GetBudgetLimitByScopeMetric loads a budget limit by scope and metric.
func (s *Store) GetBudgetLimitByScopeMetric(scope, metric string) (*BudgetLimit, error) {
	const q = `SELECT id, scope, metric, limit_value, current_value, reset_at
	           FROM budget_limits WHERE scope = ? AND metric = ?`
	limit := &BudgetLimit{}
	var resetAt string
	if err := s.db.QueryRow(q, scope, metric).Scan(&limit.ID, &limit.Scope, &limit.Metric,
		&limit.LimitValue, &limit.CurrentValue, &resetAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query budget limit %s/%s: %w", scope, metric, err)
	}
	var err error
	limit.ResetAt, err = time.Parse(time.RFC3339Nano, resetAt)
	if err != nil {
		return nil, fmt.Errorf("parse reset_at for budget limit %s/%s: %w", scope, metric, err)
	}
	return limit, nil
}

// UpdateBudgetLimit persists changes to an existing budget limit.
func (s *Store) UpdateBudgetLimit(limit *BudgetLimit) error {
	const q = `UPDATE budget_limits SET current_value = ?, reset_at = ? WHERE id = ?`
	_, err := s.db.Exec(q, limit.CurrentValue, limit.ResetAt.Format(time.RFC3339Nano), limit.ID)
	if err != nil {
		return fmt.Errorf("update budget limit %s: %w", limit.ID, err)
	}
	return nil
}

// IncrementBudget increases the current value of a budget limit.
func (s *Store) IncrementBudget(id string, delta int) error {
	const q = `UPDATE budget_limits SET current_value = current_value + ? WHERE id = ?`
	_, err := s.db.Exec(q, delta, id)
	if err != nil {
		return fmt.Errorf("increment budget %s: %w", id, err)
	}
	return nil
}

// ListBudgetLimits returns all budget limits.
func (s *Store) ListBudgetLimits() ([]*BudgetLimit, error) {
	rows, err := s.db.Query(`SELECT id, scope, metric, limit_value, current_value, reset_at
	                         FROM budget_limits`)
	if err != nil {
		return nil, fmt.Errorf("query budget limits: %w", err)
	}
	defer rows.Close()

	var limits []*BudgetLimit
	for rows.Next() {
		limit := &BudgetLimit{}
		var resetAt string
		if err := rows.Scan(&limit.ID, &limit.Scope, &limit.Metric, &limit.LimitValue,
			&limit.CurrentValue, &resetAt); err != nil {
			return nil, fmt.Errorf("scan budget limit: %w", err)
		}
		var parseErr error
		limit.ResetAt, parseErr = time.Parse(time.RFC3339Nano, resetAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse reset_at: %w", parseErr)
		}
		limits = append(limits, limit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate budget limits: %w", err)
	}
	return limits, nil
}

// DeleteBudgetLimit removes a budget limit by ID.
func (s *Store) DeleteBudgetLimit(id string) error {
	const q = `DELETE FROM budget_limits WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete budget limit %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

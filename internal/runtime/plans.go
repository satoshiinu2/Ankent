package runtime

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// PlanStatus represents the lifecycle state of a plan.
type PlanStatus string

const (
	PlanStatusActive    PlanStatus = "active"
	PlanStatusCompleted PlanStatus = "completed"
	PlanStatusAbandoned PlanStatus = "abandoned"
	PlanStatusPaused    PlanStatus = "paused"
)

// Plan represents a decomposition of a user request into executable steps.
type Plan struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	SessionID   string     `json:"session_id"`
	Description string     `json:"description"`
	Status      PlanStatus `json:"status"`
	Priority    int        `json:"priority"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// NewPlan creates a new active plan.
func NewPlan(id, projectID, sessionID, description string, priority int) *Plan {
	now := time.Now()
	return &Plan{
		ID:          id,
		ProjectID:   projectID,
		SessionID:   sessionID,
		Description: description,
		Status:      PlanStatusActive,
		Priority:    priority,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// InsertPlan persists a new plan.
func (s *Store) InsertPlan(plan *Plan) error {
	const q = `INSERT INTO plans (id, project_id, session_id, description, status, priority, created_at, updated_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, plan.ID, plan.ProjectID, plan.SessionID, plan.Description,
		plan.Status, plan.Priority, plan.CreatedAt.Format(time.RFC3339Nano), plan.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert plan %s: %w", plan.ID, err)
	}
	s.log.Info("plan inserted", "id", plan.ID, "project_id", plan.ProjectID)
	return nil
}

// GetPlan loads a plan by ID.
func (s *Store) GetPlan(id string) (*Plan, error) {
	const q = `SELECT id, project_id, session_id, description, status, priority, created_at, updated_at
	           FROM plans WHERE id = ?`
	plan := &Plan{}
	var createdAt, updatedAt string
	var status string
	if err := s.db.QueryRow(q, id).Scan(&plan.ID, &plan.ProjectID, &plan.SessionID, &plan.Description,
		&status, &plan.Priority, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query plan %s: %w", id, err)
	}
	plan.Status = PlanStatus(status)
	var err error
	plan.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for plan %s: %w", id, err)
	}
	plan.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at for plan %s: %w", id, err)
	}
	return plan, nil
}

// ListPlans returns plans, optionally filtered by status and/or project.
func (s *Store) ListPlans(status PlanStatus, projectID string) ([]*Plan, error) {
	var rows *sql.Rows
	var err error
	switch {
	case status != "" && projectID != "":
		rows, err = s.db.Query(`SELECT id, project_id, session_id, description, status, priority, created_at, updated_at
		                        FROM plans WHERE status = ? AND project_id = ? ORDER BY priority DESC, created_at`,
			status, projectID)
	case status != "":
		rows, err = s.db.Query(`SELECT id, project_id, session_id, description, status, priority, created_at, updated_at
		                        FROM plans WHERE status = ? ORDER BY priority DESC, created_at`, status)
	case projectID != "":
		rows, err = s.db.Query(`SELECT id, project_id, session_id, description, status, priority, created_at, updated_at
		                        FROM plans WHERE project_id = ? ORDER BY priority DESC, created_at`, projectID)
	default:
		rows, err = s.db.Query(`SELECT id, project_id, session_id, description, status, priority, created_at, updated_at
		                        FROM plans ORDER BY priority DESC, created_at`)
	}
	if err != nil {
		return nil, fmt.Errorf("query plans: %w", err)
	}
	defer rows.Close()

	var plans []*Plan
	for rows.Next() {
		plan := &Plan{}
		var createdAt, updatedAt string
		var status string
		if err := rows.Scan(&plan.ID, &plan.ProjectID, &plan.SessionID, &plan.Description,
			&status, &plan.Priority, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		plan.Status = PlanStatus(status)
		var parseErr error
		plan.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		plan.UpdatedAt, parseErr = time.Parse(time.RFC3339Nano, updatedAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse updated_at: %w", parseErr)
		}
		plans = append(plans, plan)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate plans: %w", err)
	}
	return plans, nil
}

// UpdatePlan persists changes to an existing plan.
func (s *Store) UpdatePlan(plan *Plan) error {
	const q = `UPDATE plans SET project_id = ?, session_id = ?, description = ?, status = ?,
	           priority = ?, updated_at = ? WHERE id = ?`
	_, err := s.db.Exec(q, plan.ProjectID, plan.SessionID, plan.Description, plan.Status,
		plan.Priority, plan.UpdatedAt.Format(time.RFC3339Nano), plan.ID)
	if err != nil {
		return fmt.Errorf("update plan %s: %w", plan.ID, err)
	}
	return nil
}

// DeletePlan removes a plan by ID.
func (s *Store) DeletePlan(id string) error {
	const q = `DELETE FROM plans WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete plan %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// PlanStepStatus represents the lifecycle state of a plan step.
type PlanStepStatus string

const (
	PlanStepStatusPending   PlanStepStatus = "pending"
	PlanStepStatusRunning   PlanStepStatus = "running"
	PlanStepStatusCompleted PlanStepStatus = "completed"
	PlanStepStatusFailed    PlanStepStatus = "failed"
	PlanStepStatusCancelled PlanStepStatus = "cancelled"
)

// PlanStep represents a single step within a plan.
type PlanStep struct {
	ID          string         `json:"id"`
	PlanID      string         `json:"plan_id"`
	ToolID      string         `json:"tool_id,omitempty"`
	ProjectID   string         `json:"project_id"`
	Description string         `json:"description"`
	DependsOn   []string       `json:"depends_on,omitempty"`
	Status      PlanStepStatus `json:"status"`
	Parameters  string         `json:"parameters,omitempty"` // JSON
	Result      string         `json:"result,omitempty"`     // JSON
	Error       string         `json:"error,omitempty"`
	StartedAt   *time.Time     `json:"started_at,omitempty"`
	CompletedAt *time.Time     `json:"completed_at,omitempty"`
	CreatedAt   *time.Time     `json:"created_at,omitempty"`
}

// IsTerminal reports whether the plan step is in a terminal state.
func (s PlanStepStatus) IsTerminal() bool {
	return s == PlanStepStatusCompleted || s == PlanStepStatusFailed || s == PlanStepStatusCancelled
}

// NewPlanStep creates a new pending plan step.
func NewPlanStep(id, planID, projectID, description string, dependsOn []string) *PlanStep {
	return &PlanStep{
		ID:          id,
		PlanID:      planID,
		ProjectID:   projectID,
		Description: description,
		DependsOn:   dependsOn,
		Status:      PlanStepStatusPending,
	}
}

// DependsOnJSON returns the depends_on as a JSON string for storage.
func (p *PlanStep) DependsOnJSON() string {
	b, _ := json.Marshal(p.DependsOn)
	return string(b)
}

// InsertPlanStep persists a new plan step.
func (s *Store) InsertPlanStep(step *PlanStep) error {
	const q = `INSERT INTO plan_steps (id, plan_id, tool_id, project_id, description, depends_on, status, parameters, result, error, started_at, completed_at, created_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, step.ID, step.PlanID, step.ToolID, step.ProjectID, step.Description,
		step.DependsOnJSON(), step.Status, step.Parameters, step.Result, step.Error,
		timePtrToStr(step.StartedAt), timePtrToStr(step.CompletedAt), time.Now().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert plan_step %s: %w", step.ID, err)
	}
	return nil
}

// GetPlanStep loads a plan step by ID.
func (s *Store) GetPlanStep(id string) (*PlanStep, error) {
	const q = `SELECT id, plan_id, tool_id, project_id, description, depends_on, status, parameters, result, error, started_at, completed_at, created_at
	           FROM plan_steps WHERE id = ?`
	step := &PlanStep{}
	var startedAt, completedAt, createdAt sql.NullString
	var dependsOn string
	if err := s.db.QueryRow(q, id).Scan(&step.ID, &step.PlanID, &step.ToolID, &step.ProjectID,
		&step.Description, &dependsOn, &step.Status, &step.Parameters, &step.Result, &step.Error,
		&startedAt, &completedAt, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query plan_step %s: %w", id, err)
	}
	if err := json.Unmarshal([]byte(dependsOn), &step.DependsOn); err != nil {
		step.DependsOn = nil
	}
	if err := parseTime(startedAt, &step.StartedAt); err != nil {
		return nil, fmt.Errorf("parse started_at for plan_step %s: %w", id, err)
	}
	if err := parseTime(completedAt, &step.CompletedAt); err != nil {
		return nil, fmt.Errorf("parse completed_at for plan_step %s: %w", id, err)
	}
	if err := parseTime(createdAt, &step.CreatedAt); err != nil {
		return nil, fmt.Errorf("parse created_at for plan_step %s: %w", id, err)
	}
	return step, nil
}

// parseTime parses a sql.NullString into a *time.Time. Empty strings result in nil.
func parseTime(s sql.NullString, t **time.Time) error {
	if !s.Valid || s.String == "" {
		*t = nil
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, s.String)
	if err != nil {
		return err
	}
	*t = &parsed
	return nil
}

// ListPlanSteps returns plan steps for a plan, ordered by creation order.
func (s *Store) ListPlanSteps(planID string) ([]*PlanStep, error) {
	rows, err := s.db.Query(`SELECT id, plan_id, tool_id, project_id, description, depends_on, status, parameters, result, error, started_at, completed_at, created_at
	                         FROM plan_steps WHERE plan_id = ? ORDER BY created_at`, planID)
	if err != nil {
		return nil, fmt.Errorf("query plan_steps: %w", err)
	}
	defer rows.Close()

	var steps []*PlanStep
	for rows.Next() {
		step := &PlanStep{}
		var startedAt, completedAt, createdAt sql.NullString
		var dependsOn string
		if err := rows.Scan(&step.ID, &step.PlanID, &step.ToolID, &step.ProjectID,
			&step.Description, &dependsOn, &step.Status, &step.Parameters, &step.Result, &step.Error,
			&startedAt, &completedAt, &createdAt); err != nil {
			return nil, fmt.Errorf("scan plan_step: %w", err)
		}
		if err := json.Unmarshal([]byte(dependsOn), &step.DependsOn); err != nil {
			step.DependsOn = nil
		}
		if err := parseTime(startedAt, &step.StartedAt); err != nil {
			return nil, fmt.Errorf("parse started_at: %w", err)
		}
		if err := parseTime(completedAt, &step.CompletedAt); err != nil {
			return nil, fmt.Errorf("parse completed_at: %w", err)
		}
		if err := parseTime(createdAt, &step.CreatedAt); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		steps = append(steps, step)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate plan_steps: %w", err)
	}
	return steps, nil
}

// ListPendingPlanSteps returns all pending plan steps for a plan.
func (s *Store) ListPendingPlanSteps(planID string) ([]*PlanStep, error) {
	rows, err := s.db.Query(`SELECT id, plan_id, tool_id, project_id, description, depends_on, status, parameters, result, error, started_at, completed_at, created_at
	                         FROM plan_steps WHERE plan_id = ? AND status = ? ORDER BY created_at`,
		planID, PlanStepStatusPending)
	if err != nil {
		return nil, fmt.Errorf("query pending plan_steps: %w", err)
	}
	defer rows.Close()

	var steps []*PlanStep
	for rows.Next() {
		step := &PlanStep{}
		var startedAt, completedAt, createdAt sql.NullString
		var dependsOn string
		if err := rows.Scan(&step.ID, &step.PlanID, &step.ToolID, &step.ProjectID,
			&step.Description, &dependsOn, &step.Status, &step.Parameters, &step.Result, &step.Error,
			&startedAt, &completedAt, &createdAt); err != nil {
			return nil, fmt.Errorf("scan plan_step: %w", err)
		}
		if err := json.Unmarshal([]byte(dependsOn), &step.DependsOn); err != nil {
			step.DependsOn = nil
		}
		if err := parseTime(startedAt, &step.StartedAt); err != nil {
			return nil, fmt.Errorf("parse started_at: %w", err)
		}
		if err := parseTime(completedAt, &step.CompletedAt); err != nil {
			return nil, fmt.Errorf("parse completed_at: %w", err)
		}
		if err := parseTime(createdAt, &step.CreatedAt); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		steps = append(steps, step)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate plan_steps: %w", err)
	}
	return steps, nil
}

// UpdatePlanStep persists changes to an existing plan step.
func (s *Store) UpdatePlanStep(step *PlanStep) error {
	const q = `UPDATE plan_steps SET plan_id = ?, tool_id = ?, project_id = ?, description = ?,
	           depends_on = ?, status = ?, parameters = ?, result = ?, error = ?, started_at = ?,
	           completed_at = ? WHERE id = ?`
	res, err := s.db.Exec(q, step.PlanID, step.ToolID, step.ProjectID, step.Description,
		step.DependsOnJSON(), step.Status, step.Parameters, step.Result, step.Error,
		timePtrToStr(step.StartedAt), timePtrToStr(step.CompletedAt), step.ID)
	if err != nil {
		return fmt.Errorf("update plan_step %s: %w", step.ID, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("update plan_step %s: no rows affected", step.ID)
	}
	return nil
}

// DeletePlanStep removes a plan step by ID.
func (s *Store) DeletePlanStep(id string) error {
	const q = `DELETE FROM plan_steps WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete plan_step %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

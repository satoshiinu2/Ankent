package runtime

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Tool represents a capability available to the planner and action executor.
type Tool struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	InputSchema     string    `json:"input_schema"`  // JSON Schema for tool input
	OutputSchema    string    `json:"output_schema"` // JSON Schema for tool output
	Permissions     []string  `json:"permissions"`   // e.g. ["file_read", "file_write", "process_exec", "network"]
	SandboxRequired bool      `json:"sandbox_required"`
	Destructive     bool      `json:"destructive"`
	CreatedAt       time.Time `json:"created_at"`
}

// NewTool creates a new tool definition.
func NewTool(id, name, description, inputSchema, outputSchema string, permissions []string, sandboxRequired, destructive bool) *Tool {
	return &Tool{
		ID:              id,
		Name:            name,
		Description:     description,
		InputSchema:     inputSchema,
		OutputSchema:    outputSchema,
		Permissions:     permissions,
		SandboxRequired: sandboxRequired,
		Destructive:     destructive,
		CreatedAt:       time.Now(),
	}
}

// PermissionsJSON returns the permissions as a JSON string for storage.
func (t *Tool) PermissionsJSON() string {
	b, _ := json.Marshal(t.Permissions)
	return string(b)
}

// InsertTool persists a new tool definition.
func (s *Store) InsertTool(tool *Tool) error {
	const q = `INSERT INTO tools (id, name, description, input_schema, output_schema, permissions, sandbox_required, destructive, created_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, tool.ID, tool.Name, tool.Description, tool.InputSchema, tool.OutputSchema,
		tool.PermissionsJSON(), boolToInt(tool.SandboxRequired), boolToInt(tool.Destructive),
		tool.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert tool %s: %w", tool.ID, err)
	}
	s.log.Info("tool inserted", "id", tool.ID, "name", tool.Name)
	return nil
}

// GetTool loads a tool by ID.
func (s *Store) GetTool(id string) (*Tool, error) {
	const q = `SELECT id, name, description, input_schema, output_schema, permissions, sandbox_required, destructive, created_at
	           FROM tools WHERE id = ?`
	tool := &Tool{}
	var createdAt string
	var permissions string
	var sandboxReq, destructive int
	if err := s.db.QueryRow(q, id).Scan(&tool.ID, &tool.Name, &tool.Description, &tool.InputSchema,
		&tool.OutputSchema, &permissions, &sandboxReq, &destructive, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query tool %s: %w", id, err)
	}
	if err := json.Unmarshal([]byte(permissions), &tool.Permissions); err != nil {
		tool.Permissions = nil
	}
	tool.SandboxRequired = sandboxReq == 1
	tool.Destructive = destructive == 1
	var err error
	tool.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for tool %s: %w", id, err)
	}
	return tool, nil
}

// GetToolByName loads a tool by name.
func (s *Store) GetToolByName(name string) (*Tool, error) {
	const q = `SELECT id, name, description, input_schema, output_schema, permissions, sandbox_required, destructive, created_at
	           FROM tools WHERE name = ?`
	tool := &Tool{}
	var createdAt string
	var permissions string
	var sandboxReq, destructive int
	if err := s.db.QueryRow(q, name).Scan(&tool.ID, &tool.Name, &tool.Description, &tool.InputSchema,
		&tool.OutputSchema, &permissions, &sandboxReq, &destructive, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query tool by name %s: %w", name, err)
	}
	if err := json.Unmarshal([]byte(permissions), &tool.Permissions); err != nil {
		tool.Permissions = nil
	}
	tool.SandboxRequired = sandboxReq == 1
	tool.Destructive = destructive == 1
	var err error
	tool.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for tool %s: %w", name, err)
	}
	return tool, nil
}

// ListTools returns all tools ordered by name.
func (s *Store) ListTools() ([]*Tool, error) {
	rows, err := s.db.Query(`SELECT id, name, description, input_schema, output_schema, permissions, sandbox_required, destructive, created_at
	                         FROM tools ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("query tools: %w", err)
	}
	defer rows.Close()

	var tools []*Tool
	for rows.Next() {
		tool := &Tool{}
		var createdAt string
		var permissions string
		var sandboxReq, destructive int
		if err := rows.Scan(&tool.ID, &tool.Name, &tool.Description, &tool.InputSchema,
			&tool.OutputSchema, &permissions, &sandboxReq, &destructive, &createdAt); err != nil {
			return nil, fmt.Errorf("scan tool: %w", err)
		}
		if err := json.Unmarshal([]byte(permissions), &tool.Permissions); err != nil {
			tool.Permissions = nil
		}
		tool.SandboxRequired = sandboxReq == 1
		tool.Destructive = destructive == 1
		var parseErr error
		tool.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		tools = append(tools, tool)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tools: %w", err)
	}
	return tools, nil
}

// UpdateTool persists changes to an existing tool.
func (s *Store) UpdateTool(tool *Tool) error {
	const q = `UPDATE tools SET name = ?, description = ?, input_schema = ?, output_schema = ?,
	           permissions = ?, sandbox_required = ?, destructive = ? WHERE id = ?`
	_, err := s.db.Exec(q, tool.Name, tool.Description, tool.InputSchema, tool.OutputSchema,
		tool.PermissionsJSON(), boolToInt(tool.SandboxRequired), boolToInt(tool.Destructive), tool.ID)
	if err != nil {
		return fmt.Errorf("update tool %s: %w", tool.ID, err)
	}
	return nil
}

// DeleteTool removes a tool by ID.
func (s *Store) DeleteTool(id string) error {
	const q = `DELETE FROM tools WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete tool %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// terminal reports whether the status is terminal.
func (s ToolCallStatus) IsTerminal() bool {
	return s == ToolCallStatusCompleted || s == ToolCallStatusFailed || s == ToolCallStatusCancelled
}

// boolToInt converts a bool to 0 or 1 for SQLite storage.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ToolCallStatus represents the lifecycle state of a tool call.
type ToolCallStatus string

const (
	ToolCallStatusPending   ToolCallStatus = "pending"
	ToolCallStatusRunning   ToolCallStatus = "running"
	ToolCallStatusCompleted ToolCallStatus = "completed"
	ToolCallStatusFailed    ToolCallStatus = "failed"
	ToolCallStatusCancelled ToolCallStatus = "cancelled"
)

// ApprovalStatus represents the user-approval state of a tool call.
type ApprovalStatus string

const (
	// ApprovalNotRequired means no user approval is needed to execute.
	ApprovalNotRequired ApprovalStatus = "not_required"
	// ApprovalPending means the call is waiting for user approval.
	ApprovalPending ApprovalStatus = "pending"
	// ApprovalApproved means the call has been approved for execution.
	ApprovalApproved ApprovalStatus = "approved"
	// ApprovalRejected means the call was rejected by the user.
	ApprovalRejected ApprovalStatus = "rejected"
)

// ToolCall represents a single invocation of a tool.
type ToolCall struct {
	ID             string         `json:"id"`
	ToolID         string         `json:"tool_id"`
	PlanStepID     string         `json:"plan_step_id,omitempty"`
	ProjectID      string         `json:"project_id,omitempty"`
	Parameters     string         `json:"parameters"` // JSON
	Status         ToolCallStatus `json:"status"`
	ApprovalStatus ApprovalStatus `json:"approval_status"`
	Result         string         `json:"result,omitempty"` // JSON
	Error          string         `json:"error,omitempty"`
	StartedAt      *time.Time     `json:"started_at,omitempty"`
	CompletedAt    *time.Time     `json:"completed_at,omitempty"`
	Backend        string         `json:"backend,omitempty"`
}

// NewToolCall creates a new pending tool call.
func NewToolCall(id, toolID, parameters string) *ToolCall {
	now := time.Now()
	return &ToolCall{
		ID:             id,
		ToolID:         toolID,
		Parameters:     parameters,
		Status:         ToolCallStatusPending,
		ApprovalStatus: ApprovalNotRequired,
		StartedAt:      &now,
	}
}

// InsertToolCall persists a new tool call.
func (s *Store) InsertToolCall(call *ToolCall) error {
	const q = `INSERT INTO tool_calls (id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, call.ID, call.ToolID, call.PlanStepID, call.ProjectID, call.Parameters,
		call.Status, call.ApprovalStatus, call.Backend, call.Result, call.Error, timePtrToStr(call.StartedAt), timePtrToStr(call.CompletedAt))
	if err != nil {
		return fmt.Errorf("insert tool_call %s: %w", call.ID, err)
	}
	return nil
}

// GetToolCall loads a tool call by ID.
func (s *Store) GetToolCall(id string) (*ToolCall, error) {
	const q = `SELECT id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at
	           FROM tool_calls WHERE id = ?`
	call := &ToolCall{}
	var startedAt, completedAt sql.NullString
	if err := s.db.QueryRow(q, id).Scan(&call.ID, &call.ToolID, &call.PlanStepID, &call.ProjectID,
		&call.Parameters, &call.Status, &call.ApprovalStatus, &call.Backend, &call.Result, &call.Error, &startedAt, &completedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query tool_call %s: %w", id, err)
	}
	if err := parseTime(startedAt, &call.StartedAt); err != nil {
		return nil, fmt.Errorf("parse started_at for tool_call %s: %w", id, err)
	}
	if err := parseTime(completedAt, &call.CompletedAt); err != nil {
		return nil, fmt.Errorf("parse completed_at for tool_call %s: %w", id, err)
	}
	return call, nil
}

// ListToolCalls returns tool calls, optionally filtered by status and/or project.
func (s *Store) ListToolCalls(status ToolCallStatus, projectID string) ([]*ToolCall, error) {
	var rows *sql.Rows
	var err error
	switch {
	case status != "" && projectID != "":
		rows, err = s.db.Query(`SELECT id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at
		                        FROM tool_calls WHERE status = ? AND project_id = ? ORDER BY started_at`,
			status, projectID)
	case status != "":
		rows, err = s.db.Query(`SELECT id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at
		                        FROM tool_calls WHERE status = ? ORDER BY started_at`, status)
	case projectID != "":
		rows, err = s.db.Query(`SELECT id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at
		                        FROM tool_calls WHERE project_id = ? ORDER BY started_at`, projectID)
	default:
		rows, err = s.db.Query(`SELECT id, tool_id, plan_step_id, project_id, parameters, status, approval_status, backend, result, error, started_at, completed_at
		                        FROM tool_calls ORDER BY started_at`)
	}
	if err != nil {
		return nil, fmt.Errorf("query tool_calls: %w", err)
	}
	defer rows.Close()

	var calls []*ToolCall
	for rows.Next() {
		call := &ToolCall{}
		var startedAt, completedAt sql.NullString
		if err := rows.Scan(&call.ID, &call.ToolID, &call.PlanStepID, &call.ProjectID,
			&call.Parameters, &call.Status, &call.ApprovalStatus, &call.Backend, &call.Result, &call.Error, &startedAt, &completedAt); err != nil {
			return nil, fmt.Errorf("scan tool_call: %w", err)
		}
		if err := parseTime(startedAt, &call.StartedAt); err != nil {
			return nil, fmt.Errorf("parse started_at: %w", err)
		}
		if err := parseTime(completedAt, &call.CompletedAt); err != nil {
			return nil, fmt.Errorf("parse completed_at: %w", err)
		}
		calls = append(calls, call)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool_calls: %w", err)
	}
	return calls, nil
}

// UpdateToolCall persists changes to an existing tool call.
func (s *Store) UpdateToolCall(call *ToolCall) error {
	const q = `UPDATE tool_calls SET tool_id = ?, plan_step_id = ?, project_id = ?, parameters = ?,
	           status = ?, approval_status = ?, backend = ?, result = ?, error = ?, started_at = ?, completed_at = ? WHERE id = ?`
	_, err := s.db.Exec(q, call.ToolID, call.PlanStepID, call.ProjectID, call.Parameters,
		call.Status, call.ApprovalStatus, call.Backend, call.Result, call.Error,
		timePtrToStr(call.StartedAt), timePtrToStr(call.CompletedAt), call.ID)
	if err != nil {
		return fmt.Errorf("update tool_call %s: %w", call.ID, err)
	}
	return nil
}

// DeleteToolCall removes a tool call by ID.
func (s *Store) DeleteToolCall(id string) error {
	const q = `DELETE FROM tool_calls WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete tool_call %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// timePtrToStr converts a *time.Time to a string for SQLite storage, or empty string if nil.
func timePtrToStr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}

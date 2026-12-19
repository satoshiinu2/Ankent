// Package action implements the Action Executor: executes tools from the Tool
// Registry through a Sandbox Backend, with async execution, cancel, timeout,
// permission/approval policy, SQLite persistence, and double-execution
// prevention. Tool definitions are strictly separated from execution; the
// executor only orchestrates validation, policy, and backend invocation.
package action

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/sandbox"
	"github.com/satoshiinu/ankent/internal/tool"
)

// ActionExecutor executes tool calls through a sandbox backend.
type ActionExecutor struct {
	toolReg  *tool.Registry
	sandbox  sandbox.Backend
	store    *runtime.Store
	pol      *Policy
	mu       sync.Mutex
	running  map[string]*runningExec
	log      *slog.Logger
}

type runningExec struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// NewActionExecutor creates an ActionExecutor wired to the given tool
// registry, sandbox backend, and store. workspacePath is used by the
// execution policy to classify paths into permission zones.
func NewActionExecutor(toolReg *tool.Registry, sb sandbox.Backend, store *runtime.Store, workspacePath string) *ActionExecutor {
	return &ActionExecutor{
		toolReg: toolReg,
		sandbox: sb,
		store:   store,
		pol: &Policy{
			WorkspacePath: workspacePath,
			Reg:           toolReg,
		},
		running: make(map[string]*runningExec),
		log:     slog.Default(),
	}
}

// Execute validates the tool call, checks policy, persists a ToolCall, and
// (if no approval is required) starts asynchronous execution. It returns the
// ToolCall. If approval is required, the call is persisted with
// ApprovalStatus=pending and is not executed until Approve is called.
//
// Execute prevents double execution: it never re-executes a call that is
// already running or terminal.
//
// toolID may be either a tool ID or a tool name; both are accepted.
func (a *ActionExecutor) Execute(ctx context.Context, toolID, parameters, planStepID, projectID string) (*runtime.ToolCall, error) {
	t := a.toolReg.GetByID(toolID)
	if t == nil {
		t = a.toolReg.Get(toolID)
	}
	if t == nil {
		return nil, fmt.Errorf("tool not registered: %s", toolID)
	}

	if err := validateParameters(parameters); err != nil {
		return nil, fmt.Errorf("invalid parameters: %w", err)
	}

	zone, approvalRequired, err := a.pol.Check(t, parameters)
	if err != nil {
		return nil, fmt.Errorf("policy check: %w", err)
	}

	// Double-execution prevention: generate a fresh ID and persist. If the
	// same call ID were ever reused, the store insert would fail on the
	// primary key constraint, which we treat as double execution.
	callID := runtime.NextID()
	approvalStatus := runtime.ApprovalNotRequired
	status := runtime.ToolCallStatusPending

	if approvalRequired {
		approvalStatus = runtime.ApprovalPending
		// Do not start execution; wait for Approve.
	}

	call := runtime.NewToolCall(callID, t.ID, parameters)
	call.PlanStepID = planStepID
	call.ProjectID = projectID
	call.ApprovalStatus = approvalStatus
	call.Status = status

	if err := a.store.InsertToolCall(call); err != nil {
		return nil, fmt.Errorf("insert tool call: %w", err)
	}

	a.log.Info("tool call created", "id", call.ID, "tool", toolID, "zone", zone,
		"approval", call.ApprovalStatus, "status", call.Status)

	if approvalStatus == runtime.ApprovalNotRequired {
		if err := a.startExecution(ctx, call); err != nil {
			return nil, fmt.Errorf("start execution: %w", err)
		}
	}

	return call, nil
}

// Approve marks a pending-approval call as approved and starts its execution.
func (a *ActionExecutor) Approve(id string) error {
	a.mu.Lock()
	if re, ok := a.running[id]; ok {
		a.mu.Unlock()
		_ = re
		return fmt.Errorf("execution already running: %s", id)
	}
	a.mu.Unlock()

	call, err := a.store.GetToolCall(id)
	if err != nil {
		return fmt.Errorf("get tool call: %w", err)
	}

	if call.ApprovalStatus != runtime.ApprovalPending {
		return fmt.Errorf("call %s is not pending approval (status=%s, approval=%s)",
			id, call.Status, call.ApprovalStatus)
	}
	if call.Status.IsTerminal() {
		return fmt.Errorf("call %s is already terminal: %s", id, call.Status)
	}

	call.ApprovalStatus = runtime.ApprovalApproved
	if err := a.store.UpdateToolCall(call); err != nil {
		return fmt.Errorf("update approval: %w", err)
	}

	return a.startExecution(context.Background(), call)
}

// Cancel requests cancellation of a running execution by ID.
func (a *ActionExecutor) Cancel(id string) error {
	a.mu.Lock()
	re, ok := a.running[id]
	a.mu.Unlock()
	if !ok {
		return fmt.Errorf("execution not running: %s", id)
	}
	re.cancel()
	return nil
}

// IsRunning returns true if an execution with the given ID is currently
// being executed by this ActionExecutor instance. Note that after a process
// restart, in-progress calls are not auto-resumed, so this may return false
// even though the call is still "running" in the store.
func (a *ActionExecutor) IsRunning(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.running[id]
	return ok
}

// GetExecution returns a tool call by ID.
func (a *ActionExecutor) GetExecution(id string) (*runtime.ToolCall, error) {
	return a.store.GetToolCall(id)
}

// ListExecutions returns tool calls, optionally filtered by status and project.
func (a *ActionExecutor) ListExecutions(status runtime.ToolCallStatus, projectID string) ([]*runtime.ToolCall, error) {
	return a.store.ListToolCalls(status, projectID)
}

// WaitFor blocks until the execution with the given ID reaches a terminal
// state, the context is canceled, or the timeout elapses. It returns the
// final ToolCall.
func (a *ActionExecutor) WaitFor(ctx context.Context, id string, timeout time.Duration) (*runtime.ToolCall, error) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		call, err := a.store.GetToolCall(id)
		if err != nil {
			return nil, fmt.Errorf("get tool call: %w", err)
		}
		if call.Status.IsTerminal() {
			return call, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			return nil, fmt.Errorf("timeout waiting for execution %s", id)
		case <-ticker.C:
			// continue polling
		}
	}
}

// startExecution begins asynchronous execution of a call. It must not be
// called for calls that require approval (Approve must be called first).
func (a *ActionExecutor) startExecution(ctx context.Context, call *runtime.ToolCall) error {
	a.mu.Lock()
	if _, exists := a.running[call.ID]; exists {
		a.mu.Unlock()
		return errors.New("execution already running")
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	a.running[call.ID] = &runningExec{cancel: cancel, done: done}
	a.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			a.mu.Lock()
			delete(a.running, call.ID)
			a.mu.Unlock()
		}()

		// Mark running.
		call.Status = runtime.ToolCallStatusRunning
		if err := a.store.UpdateToolCall(call); err != nil {
			a.log.Error("update tool call to running", "id", call.ID, "error", err)
		}

		// Build sandbox spec from tool + parameters.
		t := a.toolReg.GetByID(call.ToolID)
		if t == nil {
			a.failCall(call, fmt.Errorf("tool not registered: %s", call.ToolID))
			return
		}
		spec, err := buildSpec(t, call.Parameters)
		if err != nil {
			a.failCall(call, fmt.Errorf("build spec: %w", err))
			return
		}

		// Execute via sandbox backend.
		result, err := a.sandbox.Execute(ctx, spec)
		if err != nil {
			a.failCall(call, fmt.Errorf("sandbox execute: %w", err))
			return
		}

		// Apply result to the call.
		call.Status = runtime.ToolCallStatus(result.Status)
		call.Result = result.Stdout
		call.Error = result.Error
		call.StartedAt = result.StartedAt
		call.CompletedAt = result.CompletedAt
		call.Backend = result.Backend
		if result.ExitCode != 0 && call.Error == "" {
			call.Error = fmt.Sprintf("exit code %d", result.ExitCode)
		}
		if result.Stderr != "" && call.Error == "" {
			call.Error = result.Stderr
		}

		if err := a.store.UpdateToolCall(call); err != nil {
			a.log.Error("update tool call with result", "id", call.ID, "error", err)
		}
	}()

	return nil
}

// failCall marks a call as failed with the given error.
func (a *ActionExecutor) failCall(call *runtime.ToolCall, err error) {
	call.Status = runtime.ToolCallStatusFailed
	call.Error = err.Error()
	now := time.Now()
	call.CompletedAt = &now
	if uErr := a.store.UpdateToolCall(call); uErr != nil {
		a.log.Error("update failed tool call", "id", call.ID, "error", uErr)
	}
}

// buildSpec converts a tool definition and parameter JSON into a sandbox Spec.
func buildSpec(t *runtime.Tool, parameters string) (*sandbox.Spec, error) {
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(parameters), &raw); err != nil {
		return nil, fmt.Errorf("parse parameters: %w", err)
	}

	switch t.Name {
	case "code_exec":
		cmd, ok := raw["command"].(string)
		if !ok || cmd == "" {
			return nil, errors.New("code_exec requires 'command' parameter")
		}
		workdir, _ := raw["workdir"].(string)
		return &sandbox.Spec{
			ID:        runtime.NextID(),
			ToolID:    t.ID,
			Command:   "sh",
			Args:      []string{"-c", cmd},
			WorkDir:   workdir,
			Timeout:   30 * time.Second,
		}, nil

	case "file_read":
		path, ok := raw["path"].(string)
		if !ok || path == "" {
			return nil, errors.New("file_read requires 'path' parameter")
		}
		return &sandbox.Spec{
			ID:       runtime.NextID(),
			ToolID:   t.ID,
			Command:  "cat",
			Args:     []string{path},
			Timeout:  10 * time.Second,
		}, nil

	case "file_delete":
		path, ok := raw["path"].(string)
		if !ok || path == "" {
			return nil, errors.New("file_delete requires 'path' parameter")
		}
		return &sandbox.Spec{
			ID:       runtime.NextID(),
			ToolID:   t.ID,
			Command:  "rm",
			Args:     []string{"-f", path},
			Timeout:  10 * time.Second,
		}, nil

	case "network_request":
		url, ok := raw["url"].(string)
		if !ok || url == "" {
			return nil, errors.New("network_request requires 'url' parameter")
		}
		method, _ := raw["method"].(string)
		if method == "" {
			method = "GET"
		}
		return &sandbox.Spec{
			ID:       runtime.NextID(),
			ToolID:   t.ID,
			Command:  "curl",
			Args:     []string{"-s", "-o", "/dev/null", "-w", "%{http_code}", "-X", method, url},
			Timeout:  15 * time.Second,
		}, nil

	default:
		return nil, fmt.Errorf("tool %q has no execution handler", t.Name)
	}
}

// validateParameters checks that the parameters string is valid JSON (or empty).
func validateParameters(parameters string) error {
	if parameters == "" {
		return nil
	}
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(parameters), &raw); err != nil {
		return fmt.Errorf("parameters not valid JSON: %w", err)
	}
	return nil
}

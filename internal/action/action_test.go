package action

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/sandbox"
	"github.com/satoshiinu/ankent/internal/tool"
)

func newTestExecutor(t *testing.T) (*ActionExecutor, *runtime.Store, *tool.Registry, *sandbox.ProcessBackend, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Logf("store close: %v", err)
		}
	})
	reg := tool.NewRegistry(store)
	for _, def := range tool.DefaultTools() {
		if err := reg.Register(def); err != nil {
			t.Fatalf("register default tool: %v", err)
		}
	}
	sb := sandbox.NewProcessBackend()
	exe := NewActionExecutor(reg, sb, store, dir)
	return exe, store, reg, sb, dir
}

func TestActionExecuteNormal(t *testing.T) {
	exe, _, _, _, dir := newTestExecutor(t)

	ctx := context.Background()
	call, err := exe.Execute(ctx, "code_exec", `{"command":"echo hello","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	final, err := exe.WaitFor(ctx, call.ID, 5*time.Second)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if final.Status != runtime.ToolCallStatusCompleted {
		t.Errorf("status = %v, want completed", final.Status)
	}
	if final.Backend != "process" {
		t.Errorf("backend = %q, want process", final.Backend)
	}
}

func TestActionExecuteInvalidParams(t *testing.T) {
	exe, _, _, _, _ := newTestExecutor(t)

	ctx := context.Background()
	if _, err := exe.Execute(ctx, "code_exec", "not json", "", "proj-1"); err == nil {
		t.Error("expected error for invalid JSON parameters")
	}
}

func TestActionExecuteUnregisteredTool(t *testing.T) {
	exe, _, _, _, _ := newTestExecutor(t)

	ctx := context.Background()
	if _, err := exe.Execute(ctx, "nonexistent_tool", `{}`, "", "proj-1"); err == nil {
		t.Error("expected error for unregistered tool")
	}
}

func TestActionExecuteDestructiveRequiresApproval(t *testing.T) {
	exe, _, _, _, _ := newTestExecutor(t)

	ctx := context.Background()
	// file_delete is destructive → requires approval
	call, err := exe.Execute(ctx, "file_delete", `{"path":"/tmp/somefile.txt"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if call.ApprovalStatus != runtime.ApprovalPending {
		t.Errorf("approval_status = %q, want pending", call.ApprovalStatus)
	}
	if call.Status != runtime.ToolCallStatusPending {
		t.Errorf("status = %v, want pending (not running)", call.Status)
	}
	if exe.IsRunning(call.ID) {
		t.Error("execution should not be running before approval")
	}
}

func TestActionApproveThenExecute(t *testing.T) {
	exe, _, _, _, _ := newTestExecutor(t)

	ctx := context.Background()
	call, err := exe.Execute(ctx, "file_delete", `{"path":"/tmp/somefile.txt"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	if err := exe.Approve(call.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}

	// After approval, execution should start and eventually complete.
	// (IsRunning may already be false if the command is fast; we verify via WaitFor.)
	final, err := exe.WaitFor(ctx, call.ID, 5*time.Second)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if final.Status != runtime.ToolCallStatusCompleted {
		t.Errorf("status = %v, want completed", final.Status)
	}
}

func TestActionCancel(t *testing.T) {
	exe, _, _, _, dir := newTestExecutor(t)

	ctx := context.Background()
	call, err := exe.Execute(ctx, "code_exec", `{"command":"sleep 10","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	time.Sleep(100 * time.Millisecond)
	if !exe.IsRunning(call.ID) {
		t.Error("expected execution to be running")
	}

	if err := exe.Cancel(call.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	time.Sleep(200 * time.Millisecond)
	if exe.IsRunning(call.ID) {
		t.Error("expected execution to not be running after cancel")
	}

	final, err := exe.GetExecution(call.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if final.Status != runtime.ToolCallStatusCancelled {
		t.Errorf("status = %v, want cancelled", final.Status)
	}
}

func TestActionExecuteCommandFailure(t *testing.T) {
	exe, _, _, _, dir := newTestExecutor(t)

	ctx := context.Background()
	call, err := exe.Execute(ctx, "code_exec", `{"command":"exit 42","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	final, err := exe.WaitFor(ctx, call.ID, 5*time.Second)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if final.Status != runtime.ToolCallStatusFailed {
		t.Errorf("status = %v, want failed", final.Status)
	}
}

func TestActionDoubleExecutionPrevention(t *testing.T) {
	exe, _, _, _, dir := newTestExecutor(t)

	ctx := context.Background()

	// Start a long-running execution
	call, err := exe.Execute(ctx, "code_exec", `{"command":"sleep 10","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if !exe.IsRunning(call.ID) {
		t.Fatal("expected execution to be running")
	}

	// Start a DIFFERENT execution - should be allowed (different ID)
	call2, err := exe.Execute(ctx, "code_exec", `{"command":"echo hi","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute second: %v", err)
	}
	if call2.ID == call.ID {
		t.Error("second call should have different ID")
	}

	// Both can run concurrently
	final2, err := exe.WaitFor(ctx, call2.ID, 5*time.Second)
	if err != nil {
		t.Fatalf("wait second: %v", err)
	}
	if final2.Status != runtime.ToolCallStatusCompleted {
		t.Errorf("second status = %v, want completed", final2.Status)
	}

	// Clean up the long-running call so its goroutine doesn't outlive the store.
	if err := exe.Cancel(call.ID); err != nil {
		t.Logf("cancel long-running call: %v", err)
	}
	// Wait for cancellation to reach terminal state before the store is cleaned up.
	if _, err := exe.WaitFor(ctx, call.ID, 5*time.Second); err != nil {
		t.Logf("wait for cancelled call: %v", err)
	}
}

func TestActionListExecutions(t *testing.T) {
	exe, _, _, _, dir := newTestExecutor(t)

	ctx := context.Background()
	call, err := exe.Execute(ctx, "code_exec", `{"command":"echo hi","workdir":"`+dir+`"}`, "step-1", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	executions, err := exe.ListExecutions("", "proj-1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(executions) == 0 {
		t.Error("expected at least one execution")
	}
	found := false
	for _, e := range executions {
		if e.ID == call.ID {
			found = true
			if e.ProjectID != "proj-1" {
				t.Errorf("project_id = %q, want %q", e.ProjectID, "proj-1")
			}
			if e.PlanStepID != "step-1" {
				t.Errorf("plan_step_id = %q, want %q", e.PlanStepID, "step-1")
			}
		}
	}
	if !found {
		t.Error("expected to find the created execution in list")
	}
}

func TestActionPersistenceAndRestore(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "persist.db")

	// First store: create and complete an execution
	store1, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	reg1 := tool.NewRegistry(store1)
	for _, def := range tool.DefaultTools() {
		if err := reg1.Register(def); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	exe1 := NewActionExecutor(reg1, sandbox.NewProcessBackend(), store1, dir)

	ctx := context.Background()
	call, err := exe1.Execute(ctx, "code_exec", `{"command":"echo persist","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	final, err := exe1.WaitFor(ctx, call.ID, 5*time.Second)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if final.Status != runtime.ToolCallStatusCompleted {
		t.Errorf("status = %v, want completed", final.Status)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Second store: reopen on same DB, verify the call is restored
	store2, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store 2: %v", err)
	}
	defer store2.Close()

	reg2 := tool.NewDefaultRegistry(store2)
	exe2 := NewActionExecutor(reg2, sandbox.NewProcessBackend(), store2, dir)

	restored, err := exe2.GetExecution(call.ID)
	if err != nil {
		t.Fatalf("get restored: %v", err)
	}
	if restored.Status != runtime.ToolCallStatusCompleted {
		t.Errorf("restored status = %v, want completed", restored.Status)
	}
	if restored.Result != "persist\n" {
		t.Errorf("restored result = %q, want %q", restored.Result, "persist\n")
	}
	if restored.Backend != "process" {
		t.Errorf("restored backend = %q, want process", restored.Backend)
	}

	// Should NOT auto-resume (running calls stay as-is after restart)
	if restored.Status == runtime.ToolCallStatusRunning {
		t.Error("running calls should not be auto-resumed after restart")
	}
}

func TestActionRunningCallsNotAutoResumed(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "autorestore.db")

	store1, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	reg1 := tool.NewRegistry(store1)
	for _, def := range tool.DefaultTools() {
		if err := reg1.Register(def); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	exe1 := NewActionExecutor(reg1, sandbox.NewProcessBackend(), store1, dir)

	ctx := context.Background()
	call, err := exe1.Execute(ctx, "code_exec", `{"command":"sleep 10","workdir":"`+dir+`"}`, "", "proj-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if !exe1.IsRunning(call.ID) {
		t.Fatal("expected execution to be running")
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	// Reopen store: the running call should still be running in the DB
	// (not auto-resumed by the new executor)
	store2, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store 2: %v", err)
	}
	defer store2.Close()
	reg2 := tool.NewDefaultRegistry(store2)
	exe2 := NewActionExecutor(reg2, sandbox.NewProcessBackend(), store2, dir)

	restored, err := exe2.GetExecution(call.ID)
	if err != nil {
		t.Fatalf("get restored: %v", err)
	}
	// It should still show as running in the DB (was interrupted)
	if restored.Status != runtime.ToolCallStatusRunning {
		t.Errorf("restored status = %v, want running (interrupted, not auto-resumed)", restored.Status)
	}
	// The new executor should NOT show it as running (no goroutine for it)
	if exe2.IsRunning(call.ID) {
		t.Error("new executor should not track old running calls")
	}
}

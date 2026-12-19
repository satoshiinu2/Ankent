package runtime

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func tempStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Logf("store close: %v", err)
		}
	})
	return store, dbPath
}

func TestStoreInsertAndGet(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := store.Get("t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != "t1" {
		t.Errorf("id = %q, want %q", got.ID, "t1")
	}
	if got.Type != "echo" {
		t.Errorf("type = %q, want %q", got.Type, "echo")
	}
	if got.Status != TaskStatusPending {
		t.Errorf("status = %q, want %q", got.Status, TaskStatusPending)
	}
	if string(got.Payload) != "hello" {
		t.Errorf("payload = %q, want %q", string(got.Payload), "hello")
	}
	if got.CreatedAt.IsZero() {
		t.Error("created_at should not be zero")
	}
}

func TestStoreGetNotFound(t *testing.T) {
	store, _ := tempStore(t)
	if _, err := store.Get("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
}

func TestStoreUpdateAndTransition(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	got.Result = []byte("world")
	if err := got.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := got.Transition(TaskStatusCompleted); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(got); err != nil {
		t.Fatalf("update: %v", err)
	}

	again, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != TaskStatusCompleted {
		t.Errorf("status = %q, want %q", again.Status, TaskStatusCompleted)
	}
	if string(again.Result) != "world" {
		t.Errorf("result = %q, want %q", string(again.Result), "world")
	}
}

func TestStoreUpdateRegressesTransition(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", 0, []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Get("t1")
	if err := got.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := got.Transition(TaskStatusCompleted); err != nil {
		t.Fatal(err)
	}
	// try to go back to pending - rejected by Task.Transition
	if err := got.Transition(TaskStatusPending); err == nil {
		t.Fatal("expected error for completed->pending")
	}
	// persisting the completed state is fine
	if err := store.Update(got); err != nil {
		t.Fatalf("update completed task: %v", err)
	}
}

func TestStoreListPending(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		tt := NewTask(nilTaskID(i), "echo", 0, []byte("x"))
		if err := store.Insert(tt); err != nil {
			t.Fatal(err)
		}
	}
	// mark one completed
	done, _ := store.Get(nilTaskID(0))
	if err := done.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	done.Transition(TaskStatusCompleted)
	if err := store.Update(done); err != nil {
		t.Fatal(err)
	}

	pending, err := store.List(TaskStatusPending)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Errorf("pending count = %d, want 2", len(pending))
	}
	all, err := store.List("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("all count = %d, want 3", len(all))
	}
}

func TestStoreListOrdersByPriority(t *testing.T) {
	store, _ := tempStore(t)
	low := NewTask("low", "echo", 0, []byte("x"))
	high := NewTask("high", "echo", 10, []byte("x"))
	mid := NewTask("mid", "echo", 5, []byte("x"))
	// Insert out of priority order
	if err := store.Insert(low); err != nil {
		t.Fatal(err)
	}
	if err := store.Insert(high); err != nil {
		t.Fatal(err)
	}
	if err := store.Insert(mid); err != nil {
		t.Fatal(err)
	}

	pending, err := store.List(TaskStatusPending)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 3 {
		t.Fatalf("pending count = %d, want 3", len(pending))
	}
	// Higher priority first: high(10), mid(5), low(0)
	if pending[0].ID != "high" || pending[1].ID != "mid" || pending[2].ID != "low" {
		t.Errorf("order = %v, want [high mid low]", func() []string {
			ids := make([]string, len(pending))
			for i, t := range pending {
				ids[i] = t.ID
			}
			return ids
		}())
	}
}

func nilTaskID(i int) string {
	return string(rune('a' + i))
}

func TestStoreRoundTripTimestamps(t *testing.T) {
	store, _ := tempStore(t)
	now := time.Now()
	task := NewTask("t1", "echo", 0, []byte("hello"))
	task.CreatedAt = now
	task.UpdatedAt = now
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.CreatedAt.Equal(now) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, now)
	}
	if !got.UpdatedAt.Equal(now) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, now)
	}
}

// --- Tool tests ---

func TestStoreToolRoundTrip(t *testing.T) {
	store, _ := tempStore(t)
	tool := NewTool("tool-1", "file_read", "Read a file",
		`{"type":"object"}`, `{"type":"object"}`,
		[]string{PermFileRead}, false, false)
	if err := store.InsertTool(tool); err != nil {
		t.Fatalf("insert tool: %v", err)
	}

	got, err := store.GetTool("tool-1")
	if err != nil {
		t.Fatalf("get tool: %v", err)
	}
	if got.ID != "tool-1" {
		t.Errorf("id = %q, want %q", got.ID, "tool-1")
	}
	if got.Name != "file_read" {
		t.Errorf("name = %q, want %q", got.Name, "file_read")
	}
	if got.SandboxRequired {
		t.Error("sandbox_required should be false")
	}
	if got.Destructive {
		t.Error("destructive should be false")
	}
}

func TestStoreToolByName(t *testing.T) {
	store, _ := tempStore(t)
	tool := NewTool("tool-2", "file_write", "Write a file",
		`{"type":"object"}`, `{"type":"object"}`,
		[]string{PermFileWrite}, false, false)
	if err := store.InsertTool(tool); err != nil {
		t.Fatalf("insert tool: %v", err)
	}

	got, err := store.GetToolByName("file_write")
	if err != nil {
		t.Fatalf("get tool by name: %v", err)
	}
	if got.ID != "tool-2" {
		t.Errorf("id = %q, want %q", got.ID, "tool-2")
	}
}

func TestStoreToolNotFound(t *testing.T) {
	store, _ := tempStore(t)
	if _, err := store.GetTool("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
	if _, err := store.GetToolByName("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
}

func TestStoreListTools(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		tool := NewTool(nilToolID(i), fmt.Sprintf("tool_%d", i), "desc",
			`{"type":"object"}`, `{"type":"object"}`,
			[]string{PermFileRead}, false, false)
		if err := store.InsertTool(tool); err != nil {
			t.Fatalf("insert tool: %v", err)
		}
	}
	tools, err := store.ListTools()
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(tools) != 3 {
		t.Errorf("tool count = %d, want 3", len(tools))
	}
}

func TestStoreUpdateTool(t *testing.T) {
	store, _ := tempStore(t)
	tool := NewTool("tool-3", "file_delete", "Delete a file",
		`{"type":"object"}`, `{"type":"object"}`,
		[]string{PermFileDelete}, false, true)
	if err := store.InsertTool(tool); err != nil {
		t.Fatalf("insert tool: %v", err)
	}
	tool.Description = "Delete a file permanently"
	if err := store.UpdateTool(tool); err != nil {
		t.Fatalf("update tool: %v", err)
	}
	got, err := store.GetTool("tool-3")
	if err != nil {
		t.Fatalf("get tool: %v", err)
	}
	if got.Description != "Delete a file permanently" {
		t.Errorf("description = %q, want %q", got.Description, "Delete a file permanently")
	}
}

func TestStoreDeleteTool(t *testing.T) {
	store, _ := tempStore(t)
	tool := NewTool("tool-4", "code_exec", "Execute code",
		`{"type":"object"}`, `{"type":"object"}`,
		[]string{PermProcessExec}, true, false)
	if err := store.InsertTool(tool); err != nil {
		t.Fatalf("insert tool: %v", err)
	}
	if err := store.DeleteTool("tool-4"); err != nil {
		t.Fatalf("delete tool: %v", err)
	}
	if _, err := store.GetTool("tool-4"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound after delete, got %v", err)
	}
}

// --- ToolCall tests ---

func TestStoreToolCallRoundTrip(t *testing.T) {
	store, _ := tempStore(t)
	started := time.Now()
	call := &ToolCall{
		ID:         "tc-1",
		ToolID:     "tool-1",
		ProjectID:  "proj-1",
		Parameters: `{"path":"/tmp/test"}`,
		Status:     ToolCallStatusPending,
		StartedAt:  &started,
	}
	if err := store.InsertToolCall(call); err != nil {
		t.Fatalf("insert tool_call: %v", err)
	}

	got, err := store.GetToolCall("tc-1")
	if err != nil {
		t.Fatalf("get tool_call: %v", err)
	}
	if got.ID != "tc-1" {
		t.Errorf("id = %q, want %q", got.ID, "tc-1")
	}
	if got.ProjectID != "proj-1" {
		t.Errorf("project_id = %q, want %q", got.ProjectID, "proj-1")
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(started) {
		t.Errorf("started_at = %v, want %v", got.StartedAt, started)
	}
}

func TestStoreListToolCalls(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		call := &ToolCall{
			ID:         fmt.Sprintf("tc-%d", i),
			ToolID:     "tool-1",
			ProjectID:  "proj-1",
			Parameters: `{"path":"/tmp/test"}`,
			Status:     ToolCallStatusPending,
		}
		if err := store.InsertToolCall(call); err != nil {
			t.Fatalf("insert tool_call: %v", err)
		}
	}
	calls, err := store.ListToolCalls(ToolCallStatusPending, "proj-1")
	if err != nil {
		t.Fatalf("list tool_calls: %v", err)
	}
	if len(calls) != 3 {
		t.Errorf("tool_call count = %d, want 3", len(calls))
	}
}

func TestStoreToolCallNotFound(t *testing.T) {
	store, _ := tempStore(t)
	if _, err := store.GetToolCall("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
}

// --- Plan tests ---

func TestStorePlanRoundTrip(t *testing.T) {
	store, _ := tempStore(t)
	plan := NewPlan("plan-1", "proj-1", "sess-1", "Build a web app", 5)
	if err := store.InsertPlan(plan); err != nil {
		t.Fatalf("insert plan: %v", err)
	}

	got, err := store.GetPlan("plan-1")
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if got.ID != "plan-1" {
		t.Errorf("id = %q, want %q", got.ID, "plan-1")
	}
	if got.ProjectID != "proj-1" {
		t.Errorf("project_id = %q, want %q", got.ProjectID, "proj-1")
	}
	if got.Status != PlanStatusActive {
		t.Errorf("status = %q, want %q", got.Status, PlanStatusActive)
	}
}

func TestStoreListPlans(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		plan := NewPlan(fmt.Sprintf("plan-%d", i), "proj-1", "sess-1",
			fmt.Sprintf("plan %d", i), i)
		if err := store.InsertPlan(plan); err != nil {
			t.Fatalf("insert plan: %v", err)
		}
	}
	plans, err := store.ListPlans(PlanStatusActive, "proj-1")
	if err != nil {
		t.Fatalf("list plans: %v", err)
	}
	if len(plans) != 3 {
		t.Errorf("plan count = %d, want 3", len(plans))
	}
}

func TestStorePlanNotFound(t *testing.T) {
	store, _ := tempStore(t)
	if _, err := store.GetPlan("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
}

// --- PlanStep tests ---

func TestStorePlanStepRoundTrip(t *testing.T) {
	store, _ := tempStore(t)
	step := NewPlanStep("step-1", "plan-1", "proj-1", "Read files", nil)
	step.ToolID = "tool-1"
	if err := store.InsertPlanStep(step); err != nil {
		t.Fatalf("insert plan_step: %v", err)
	}

	got, err := store.GetPlanStep("step-1")
	if err != nil {
		t.Fatalf("get plan_step: %v", err)
	}
	if got.ID != "step-1" {
		t.Errorf("id = %q, want %q", got.ID, "step-1")
	}
	if got.ToolID != "tool-1" {
		t.Errorf("tool_id = %q, want %q", got.ToolID, "tool-1")
	}
	if got.Status != PlanStepStatusPending {
		t.Errorf("status = %q, want %q", got.Status, PlanStepStatusPending)
	}
}

func TestStoreListPlanSteps(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		step := NewPlanStep(fmt.Sprintf("step-%d", i), "plan-1", "proj-1",
			fmt.Sprintf("step %d", i), nil)
		if err := store.InsertPlanStep(step); err != nil {
			t.Fatalf("insert plan_step: %v", err)
		}
	}
	steps, err := store.ListPlanSteps("plan-1")
	if err != nil {
		t.Fatalf("list plan_steps: %v", err)
	}
	if len(steps) != 3 {
		t.Errorf("plan_step count = %d, want 3", len(steps))
	}
}

func TestStoreListPendingPlanSteps(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		step := NewPlanStep(fmt.Sprintf("step-%d", i), "plan-1", "proj-1",
			fmt.Sprintf("step %d", i), nil)
		if err := store.InsertPlanStep(step); err != nil {
			t.Fatalf("insert plan_step: %v", err)
		}
	}
	// Mark one completed
	done, _ := store.GetPlanStep("step-0")
	done.Status = PlanStepStatusCompleted
	if err := store.UpdatePlanStep(done); err != nil {
		t.Fatalf("update plan_step: %v", err)
	}

	pending, err := store.ListPendingPlanSteps("plan-1")
	if err != nil {
		t.Fatalf("list pending plan_steps: %v", err)
	}
	if len(pending) != 2 {
		t.Errorf("pending step count = %d, want 2", len(pending))
	}
}

func TestStorePlanStepStatusIsTerminal(t *testing.T) {
	if !PlanStepStatusCompleted.IsTerminal() {
		t.Error("completed should be terminal")
	}
	if !PlanStepStatusFailed.IsTerminal() {
		t.Error("failed should be terminal")
	}
	if !PlanStepStatusCancelled.IsTerminal() {
		t.Error("cancelled should be terminal")
	}
	if PlanStepStatusPending.IsTerminal() {
		t.Error("pending should not be terminal")
	}
	if PlanStepStatusRunning.IsTerminal() {
		t.Error("running should not be terminal")
	}
}

func TestStoreUpdatePlanStep(t *testing.T) {
	store, _ := tempStore(t)
	step := NewPlanStep("step-5", "plan-1", "proj-1", "Do work", nil)
	if err := store.InsertPlanStep(step); err != nil {
		t.Fatalf("insert plan_step: %v", err)
	}
	step.Status = PlanStepStatusCompleted
	step.Result = `{"ok":true}`
	if err := store.UpdatePlanStep(step); err != nil {
		t.Fatalf("update plan_step: %v", err)
	}
	got, err := store.GetPlanStep("step-5")
	if err != nil {
		t.Fatalf("get plan_step: %v", err)
	}
	if got.Status != PlanStepStatusCompleted {
		t.Errorf("status = %q, want %q", got.Status, PlanStepStatusCompleted)
	}
	if got.Result != `{"ok":true}` {
		t.Errorf("result = %q, want %q", got.Result, `{"ok":true}`)
	}
}

func TestStoreDeletePlanStep(t *testing.T) {
	store, _ := tempStore(t)
	step := NewPlanStep("step-6", "plan-1", "proj-1", "Do work", nil)
	if err := store.InsertPlanStep(step); err != nil {
		t.Fatalf("insert plan_step: %v", err)
	}
	if err := store.DeletePlanStep("step-6"); err != nil {
		t.Fatalf("delete plan_step: %v", err)
	}
	if _, err := store.GetPlanStep("step-6"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound after delete, got %v", err)
	}
}

func nilToolID(i int) string {
	return string(rune('a' + i))
}

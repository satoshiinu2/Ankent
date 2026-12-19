package planner

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/tool"
)

// mockProvider is a test LLM provider that returns canned responses.
type mockProvider struct {
	response string
	err      error
}

func (m *mockProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &llm.Response{Content: m.response}, nil
}

func (m *mockProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: m.response}, m.err
}

func newTestPlanner(t *testing.T, provider llm.Provider) (*Planner, *runtime.Store, *tool.Registry) {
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
	// Register default tools so heuristic planning can find them.
	for _, def := range tool.DefaultTools() {
		if err := reg.Register(def); err != nil {
			t.Fatalf("register default tool: %v", err)
		}
	}
	p := NewPlanner(store, reg, provider)
	return p, store, reg
}

func TestPlannerDecomposeHeuristic(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "read the config file and write output", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}
	if plan.ID == "" {
		t.Error("plan ID should not be empty")
	}
	if plan.ProjectID != "proj-1" {
		t.Errorf("project_id = %q, want %q", plan.ProjectID, "proj-1")
	}
	if plan.Status != runtime.PlanStatusActive {
		t.Errorf("status = %q, want %q", plan.Status, runtime.PlanStatusActive)
	}

	steps, err := p.GetPlanSteps(plan.ID)
	if err != nil {
		t.Fatalf("get plan steps: %v", err)
	}
	if len(steps) == 0 {
		t.Fatal("expected at least one step")
	}
	// All steps should reference registered tools.
	for _, s := range steps {
		if s.ToolID == "" {
			t.Errorf("step %s has empty tool_id", s.ID)
		}
	}
}

func TestPlannerDecomposeNoActions(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "hello how are you", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}
	steps, err := p.GetPlanSteps(plan.ID)
	if err != nil {
		t.Fatalf("get plan steps: %v", err)
	}
	if len(steps) == 0 {
		t.Fatal("expected at least one default step")
	}
}

func TestPlannerGetReadySteps(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "read and write files", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}

	// Initially, steps with no dependencies should be ready.
	ready, err := p.GetReadySteps(plan.ID)
	if err != nil {
		t.Fatalf("get ready steps: %v", err)
	}
	t.Logf("initial ready: %d steps, first=%s", len(ready), func() string { if len(ready) > 0 { return ready[0].Description }; return "" }())
	if len(ready) == 0 {
		t.Fatal("expected at least one ready step")
	}

	// Mark the first step complete, then check again.
	if err := p.MarkStepCompleted(ready[0].ID, `{"ok":true}`); err != nil {
		t.Fatalf("mark step completed: %v", err)
	}
	ready2, err := p.GetReadySteps(plan.ID)
	if err != nil {
		t.Fatalf("get ready steps: %v", err)
	}
	// The completed step should no longer be ready.
	for _, s := range ready2 {
		if s.ID == ready[0].ID {
			t.Errorf("completed step %s should not be ready", s.ID)
		}
	}
}

func TestPlannerMarkStepFailed(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "read a file", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}
	steps, err := p.GetPlanSteps(plan.ID)
	if err != nil {
		t.Fatalf("get plan steps: %v", err)
	}
	if len(steps) == 0 {
		t.Fatal("expected at least one step")
	}

	if err := p.MarkStepFailed(steps[0].ID, "tool not found"); err != nil {
		t.Fatalf("mark step failed: %v", err)
	}
	hasFailure, err := p.PlanHasFailure(plan.ID)
	if err != nil {
		t.Fatalf("plan has failure: %v", err)
	}
	if !hasFailure {
		t.Error("expected plan to have a failure")
	}
}

func TestPlannerIsPlanComplete(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "read a file", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}

	complete, err := p.IsPlanComplete(plan.ID)
	if err != nil {
		t.Fatalf("is plan complete: %v", err)
	}
	if complete {
		t.Error("plan should not be complete with pending steps")
	}

	steps, err := p.GetPlanSteps(plan.ID)
	if err != nil {
		t.Fatalf("get plan steps: %v", err)
	}
	for _, s := range steps {
		if err := p.MarkStepCompleted(s.ID, `{"ok":true}`); err != nil {
			t.Fatalf("mark step completed: %v", err)
		}
	}
	complete, err = p.IsPlanComplete(plan.ID)
	if err != nil {
		t.Fatalf("is plan complete: %v", err)
	}
	if !complete {
		t.Error("plan should be complete when all steps are terminal")
	}
}

func TestPlannerReplan(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	plan, err := p.Decompose(context.Background(), "read and write", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}

	newPlan, err := p.Replan(plan.ID, "step failed due to timeout")
	if err != nil {
		t.Fatalf("replan: %v", err)
	}
	if newPlan.ID == plan.ID {
		t.Error("new plan should have a different ID")
	}
	if newPlan.ProjectID != "proj-1" {
		t.Errorf("new plan project_id = %q, want %q", newPlan.ProjectID, "proj-1")
	}
	// Original should be abandoned.
	orig, err := p.GetPlan(plan.ID)
	if err != nil {
		t.Fatalf("get original plan: %v", err)
	}
	if orig.Status != runtime.PlanStatusAbandoned {
		t.Errorf("original status = %q, want %q", orig.Status, runtime.PlanStatusAbandoned)
	}
}

func TestPlannerValidateStepsUnknownTool(t *testing.T) {
	// This tests via Decompose: a step with an unknown tool ID should fail.
	// We simulate by directly inserting a step with a bad tool ID.
	p, store, _ := newTestPlanner(t, nil)
	plan := runtime.NewPlan("plan-bad", "proj-1", "sess-1", "test", 5)
	if err := store.InsertPlan(plan); err != nil {
		t.Fatalf("insert plan: %v", err)
	}
	step := runtime.NewPlanStep("step-bad", "plan-bad", "proj-1", "do something", nil)
	step.ToolID = "nonexistent_tool"
	if err := store.InsertPlanStep(step); err != nil {
		t.Fatalf("insert plan step: %v", err)
	}

	// validateSteps should reject the unknown tool ID.
	if err := p.validateSteps([]*runtime.PlanStep{step}); err == nil {
		t.Error("expected error for unknown tool ID")
	}
}

// mockProviderWithInvalidJSON returns invalid JSON to test LLM error handling.
type invalidJSONProvider struct{}

func (m *invalidJSONProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	return &llm.Response{Content: "not valid json at all"}, nil
}

func (m *invalidJSONProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: "not valid json at all"}, nil
}

func TestPlannerDecomposeLLMInvalidJSON(t *testing.T) {
	p, _, _ := newTestPlanner(t, &invalidJSONProvider{})
	if _, err := p.Decompose(context.Background(), "do something", "proj-1", "sess-1"); err == nil {
		t.Error("expected error for invalid LLM JSON response")
	}
}

// mockProviderWithEmptySteps returns a valid JSON with no steps.
type emptyStepsProvider struct{}

func (m *emptyStepsProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": []}`}, nil
}

func (m *emptyStepsProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": []}`}, nil
}

func TestPlannerDecomposeLLMEmptySteps(t *testing.T) {
	p, _, _ := newTestPlanner(t, &emptyStepsProvider{})
	if _, err := p.Decompose(context.Background(), "do something", "proj-1", "sess-1"); err == nil {
		t.Error("expected error for empty plan from LLM")
	}
}

// mockProviderWithBadTool returns steps referencing an unknown tool.
type badToolProvider struct{}

func (m *badToolProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": [{"description": "do x", "tool_id": "nonexistent_tool", "parameters": {}, "depends_on": []}]}`}, nil
}

func (m *badToolProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": [{"description": "do x", "tool_id": "nonexistent_tool", "parameters": {}, "depends_on": []}]}`}, nil
}

func TestPlannerDecomposeLLMBadToolID(t *testing.T) {
	p, _, _ := newTestPlanner(t, &badToolProvider{})
	if _, err := p.Decompose(context.Background(), "do something", "proj-1", "sess-1"); err == nil {
		t.Error("expected error for LLM step referencing unknown tool")
	}
}

// mockProviderWithCycle returns steps with circular dependencies.
type cycleProvider struct{}

func (m *cycleProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	// Step 0 depends on step 1 (forward reference) - should be rejected.
	return &llm.Response{Content: `{"steps": [
		{"description": "step a", "tool_id": "file_read", "parameters": {}, "depends_on": [1]},
		{"description": "step b", "tool_id": "file_write", "parameters": {}, "depends_on": []}
	]}`}, nil
}

func (m *cycleProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": [
		{"description": "step a", "tool_id": "file_read", "parameters": {}, "depends_on": [1]},
		{"description": "step b", "tool_id": "file_write", "parameters": {}, "depends_on": []}
	]}`}, nil
}

func TestPlannerDecomposeLLMCircularDependency(t *testing.T) {
	p, _, _ := newTestPlanner(t, &cycleProvider{})
	if _, err := p.Decompose(context.Background(), "do something", "proj-1", "sess-1"); err == nil {
		t.Error("expected error for forward dependency reference")
	}
}

// TestPlannerDetectCycles tests cycle detection directly via validateSteps.
func TestPlannerDetectCycles(t *testing.T) {
	p, _, _ := newTestPlanner(t, nil)
	// Create steps with a cycle: A -> B -> A
	stepA := runtime.NewPlanStep("step-a", "plan-1", "proj-1", "step a", []string{"step-b"})
	stepB := runtime.NewPlanStep("step-b", "plan-1", "proj-1", "step b", []string{"step-a"})
	if err := p.validateSteps([]*runtime.PlanStep{stepA, stepB}); err == nil {
		t.Error("expected error for circular dependency")
	}
}

// mockProviderWithValidSteps returns a valid multi-step plan.
type validStepsProvider struct{}

func (m *validStepsProvider) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": [
		{"description": "read input", "tool_id": "file_read", "parameters": {"path": "/tmp/in"}, "depends_on": []},
		{"description": "process data", "tool_id": "code_exec", "parameters": {"command": "cat /tmp/in"}, "depends_on": [0]},
		{"description": "write output", "tool_id": "file_write", "parameters": {"path": "/tmp/out", "content": "result"}, "depends_on": [1]}
	]}`}, nil
}

func (m *validStepsProvider) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	return &llm.Response{Content: `{"steps": [
		{"description": "read input", "tool_id": "file_read", "parameters": {"path": "/tmp/in"}, "depends_on": []},
		{"description": "process data", "tool_id": "code_exec", "parameters": {"command": "cat /tmp/in"}, "depends_on": [1]},
		{"description": "write output", "tool_id": "file_write", "parameters": {"path": "/tmp/out", "content": "result"}, "depends_on": [2]}
	]}`}, nil
}

func TestPlannerDecomposeLLMValidSteps(t *testing.T) {
	p, _, _ := newTestPlanner(t, &validStepsProvider{})
	plan, err := p.Decompose(context.Background(), "process a file", "proj-1", "sess-1")
	if err != nil {
		t.Fatalf("decompose: %v", err)
	}
	steps, err := p.GetPlanSteps(plan.ID)
	if err != nil {
		t.Fatalf("get plan steps: %v", err)
	}
	for _, s := range steps {
		t.Logf("decomposed step: id=%s desc=%s tool=%s deps=%v", s.ID, s.Description, s.ToolID, s.DependsOn)
	}
	// Check for duplicate IDs
	idSet := make(map[string]bool)
	for _, s := range steps {
		if idSet[s.ID] {
			t.Fatalf("duplicate step ID: %s", s.ID)
		}
		idSet[s.ID] = true
	}
	if len(steps) != 3 {
		t.Errorf("step count = %d, want 3", len(steps))
	}

	// Step 1 (no deps) should be ready initially.
	ready, err := p.GetReadySteps(plan.ID)
	if err != nil {
		t.Fatalf("get ready steps: %v", err)
	}
	if len(ready) != 1 {
		t.Errorf("ready count = %d, want 1 (only step with no deps)", len(ready))
	}
	if ready[0].Description != "read input" {
		t.Errorf("first ready step = %q, want read input", ready[0].Description)
	}

	// Mark all steps complete in dependency order, verifying each via GetPlanStep.
	for i, s := range steps {
		if err := p.MarkStepCompleted(s.ID, `{"ok":true}`); err != nil {
			t.Fatalf("mark step %d completed: %v", i, err)
		}
		// Verify the step was actually saved as completed.
		checkStep, err := p.store.GetPlanStep(s.ID)
		if err != nil {
			t.Fatalf("get plan step %d: %v", i, err)
		}
		if checkStep.Status != runtime.PlanStepStatusCompleted {
			t.Errorf("step %d (%s) status = %q, want %q", i, s.Description, checkStep.Status, runtime.PlanStepStatusCompleted)
		}
	}

	// All complete.
	complete, err := p.IsPlanComplete(plan.ID)
	if err != nil {
		t.Fatalf("is plan complete: %v", err)
	}
	if !complete {
		t.Error("plan should be complete")
	}
}

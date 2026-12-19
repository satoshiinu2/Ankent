// Package planner decomposes user requests into work units (Plans) with
// executable steps (PlanSteps), dependencies, and execution order. It also
// handles replanning when steps fail.
package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/tool"
)

// PlanJSON is the JSON structure expected from LLM-based plan generation.
type PlanJSON struct {
	Steps []StepJSON `json:"steps"`
}

// StepJSON is a single step in an LLM-generated plan.
type StepJSON struct {
	Description string                 `json:"description"`
	ToolID      string                 `json:"tool_id"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"`
	DependsOn   []int                  `json:"depends_on,omitempty"`
}

// Planner decomposes user requests into Plans with PlanSteps, determines
// dependencies and execution order, validates plans, and handles replanning.
type Planner struct {
	store    *runtime.Store
	toolReg  *tool.Registry
	provider llm.Provider // optional; when set, LLM is used for plan generation
	log      *slog.Logger
	mu       sync.RWMutex
}

// NewPlanner creates a Planner backed by the given store and tool registry.
// The llm.Provider is optional; when nil, heuristic-based planning is used.
func NewPlanner(store *runtime.Store, toolReg *tool.Registry, provider llm.Provider) *Planner {
	return &Planner{
		store:    store,
		toolReg:  toolReg,
		provider: provider,
		log:      slog.Default(),
	}
}

// Decompose takes a user request and creates a Plan with PlanSteps. It
// analyzes the request intent, selects appropriate tools, determines
// dependencies and execution order, validates the plan, and persists
// everything to SQLite.
func (p *Planner) Decompose(ctx context.Context, request, projectID, sessionID string) (*runtime.Plan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	plan := runtime.NewPlan(runtime.NextID(), projectID, sessionID, request, 5)
	if err := p.store.InsertPlan(plan); err != nil {
		return nil, fmt.Errorf("insert plan: %w", err)
	}

	var steps []*runtime.PlanStep
	var err error

	if p.provider != nil {
		steps, err = p.decomposeWithLLM(ctx, request, plan.ID, projectID)
	} else {
		steps, err = p.buildSteps(request, plan.ID, projectID)
	}
	if err != nil {
		// Mark plan as abandoned on failure.
		_ = p.store.UpdatePlan(runtime.NewPlan(plan.ID, projectID, sessionID, request, 5))
		return nil, fmt.Errorf("build steps: %w", err)
	}

	// Validate the plan: all tool IDs exist, no circular dependencies.
	if err := p.validateSteps(steps); err != nil {
		return nil, fmt.Errorf("validate plan: %w", err)
	}

	for _, step := range steps {
		if err := p.store.InsertPlanStep(step); err != nil {
			return nil, fmt.Errorf("insert plan step %s: %w", step.ID, err)
		}
	}

	p.log.Info("plan decomposed", "plan_id", plan.ID, "step_count", len(steps), "project_id", projectID)
	return plan, nil
}

// decomposeWithLLM uses the LLM provider to generate a plan in JSON format,
// then parses and validates it.
func (p *Planner) decomposeWithLLM(ctx context.Context, request, planID, projectID string) ([]*runtime.PlanStep, error) {
	defs := p.toolReg.LLMDefinitions()
	defsJSON, _ := json.Marshal(defs)

	prompt := fmt.Sprintf(`You are Ankent's planner. Decompose the user request into executable steps.

Available tools (JSON Schema):
%s

User request: %s
Project ID: %s

Return a JSON object with a "steps" array. Each step must have:
- "description": human-readable description of what the step does
- "tool_id": the ID of an available tool from the list above
- "parameters": object with parameters matching the tool's input schema
- "depends_on": array of step indices (0-based) that this step depends on

Rules:
1. Only use tool_id values that exist in the available tools list.
2. depends_on must only reference earlier step indices (no circular dependencies).
3. Parameters must match the tool's input schema.
4. Steps are executed in order unless depends_on says otherwise.

Respond with ONLY the JSON object, no markdown formatting, no explanation.`,
		string(defsJSON), request, projectID)

	messages := []llm.Message{
		{Role: "system", Content: "You are a planning assistant. Output valid JSON only."},
		{Role: "user", Content: prompt},
	}

	resp, err := p.provider.Complete(ctx, messages, nil)
	if err != nil {
		return nil, fmt.Errorf("llm completion: %w", err)
	}

	var pj PlanJSON
	if err := json.Unmarshal([]byte(resp.Content), &pj); err != nil {
		return nil, fmt.Errorf("parse LLM plan JSON: %w", err)
	}

	if len(pj.Steps) == 0 {
		return nil, fmt.Errorf("LLM returned empty plan")
	}

	steps := make([]*runtime.PlanStep, 0, len(pj.Steps))
	for i, sj := range pj.Steps {
		stepID := runtime.NextID()
		// Resolve tool name (from LLM) to tool ID.
		t := p.toolReg.Get(sj.ToolID)
		if t == nil {
			return nil, fmt.Errorf("step %d references unknown tool %s", i, sj.ToolID)
		}
		dependsOn := make([]string, 0, len(sj.DependsOn))
		for _, depIdx := range sj.DependsOn {
			if depIdx < 0 || depIdx >= i {
				return nil, fmt.Errorf("step %d depends_on references invalid step index %d", i, depIdx)
			}
			dependsOn = append(dependsOn, steps[depIdx].ID)
		}
		paramsJSON, _ := json.Marshal(sj.Parameters)
		step := runtime.NewPlanStep(stepID, planID, projectID, sj.Description, dependsOn)
		step.ToolID = t.ID
		step.Parameters = string(paramsJSON)
		steps = append(steps, step)
	}

	return steps, nil
}

// buildSteps analyzes the request and creates PlanSteps with appropriate
// tools, parameters, and dependencies using heuristics.
func (p *Planner) buildSteps(request, planID, projectID string) ([]*runtime.PlanStep, error) {
	lower := strings.ToLower(request)

	needsRead := containsAny(lower, []string{"read", "show", "cat", "open", "表示", "読ん"})
	needsWrite := containsAny(lower, []string{"create", "build", "write", "make", "generate", "作成", "書い", "実装"})
	needsExec := containsAny(lower, []string{"run", "exec", "execute", "start", "launch", "実行", "走ら"})
	needsNetwork := containsAny(lower, []string{"fetch", "download", "curl", "http", "api", "取得"})

	steps := []*runtime.PlanStep{}

	// Step 1: Read existing files (if needed)
	if needsRead {
		step := runtime.NewPlanStep(runtime.NextID(), planID, projectID,
			"Read relevant project files", nil)
		tool := p.toolReg.Get("file_read")
		if tool == nil {
			return nil, fmt.Errorf("required tool 'file_read' not registered")
		}
		step.ToolID = tool.ID
		params := map[string]interface{}{"path": projectID}
		b, _ := json.Marshal(params)
		step.Parameters = string(b)
		steps = append(steps, step)
	}

	// Step 2: Write/modify files (if needed)
	if needsWrite {
		depends := []string{}
		if len(steps) > 0 {
			depends = append(depends, steps[len(steps)-1].ID)
		}
		step := runtime.NewPlanStep(runtime.NextID(), planID, projectID,
			"Create or modify project files", depends)
		tool := p.toolReg.Get("file_write")
		if tool == nil {
			return nil, fmt.Errorf("required tool 'file_write' not registered")
		}
		step.ToolID = tool.ID
		params := map[string]interface{}{
			"path":    projectID,
			"content": request,
		}
		b, _ := json.Marshal(params)
		step.Parameters = string(b)
		steps = append(steps, step)
	}

	// Step 3: Execute/build (if needed)
	if needsExec {
		depends := []string{}
		if len(steps) > 0 {
			depends = append(depends, steps[len(steps)-1].ID)
		}
		step := runtime.NewPlanStep(runtime.NextID(), planID, projectID,
			"Run build or execution command", depends)
		tool := p.toolReg.Get("code_exec")
		if tool == nil {
			return nil, fmt.Errorf("required tool 'code_exec' not registered")
		}
		step.ToolID = tool.ID
		params := map[string]interface{}{
			"command": request,
			"workdir": projectID,
		}
		b, _ := json.Marshal(params)
		step.Parameters = string(b)
		steps = append(steps, step)
	}

	// Step 4: Network request (if needed)
	if needsNetwork {
		depends := []string{}
		if len(steps) > 0 {
			depends = append(depends, steps[len(steps)-1].ID)
		}
		step := runtime.NewPlanStep(runtime.NextID(), planID, projectID,
			"Make network request", depends)
		tool := p.toolReg.Get("network_request")
		if tool == nil {
			return nil, fmt.Errorf("required tool 'network_request' not registered")
		}
		step.ToolID = tool.ID
		params := map[string]interface{}{"url": request}
		b, _ := json.Marshal(params)
		step.Parameters = string(b)
		steps = append(steps, step)
	}

	// Default: if no specific action detected, create a single file_write step.
	if len(steps) == 0 {
		step := runtime.NewPlanStep(runtime.NextID(), planID, projectID,
			"Respond to user request", nil)
		tool := p.toolReg.Get("file_write")
		if tool == nil {
			return nil, fmt.Errorf("required tool 'file_write' not registered")
		}
		step.ToolID = tool.ID
		params := map[string]interface{}{
			"path":    projectID,
			"content": request,
		}
		b, _ := json.Marshal(params)
		step.Parameters = string(b)
		steps = append(steps, step)
	}

	return steps, nil
}

// GetPlan loads a plan by ID.
func (p *Planner) GetPlan(id string) (*runtime.Plan, error) {
	return p.store.GetPlan(id)
}

// GetPlanSteps returns all steps for a plan, ordered by creation order.
func (p *Planner) GetPlanSteps(planID string) ([]*runtime.PlanStep, error) {
	return p.store.ListPlanSteps(planID)
}

// GetReadySteps returns steps whose dependencies are all completed (or have
// no dependencies), and which are themselves pending. These are the steps
// ready to execute next.
func (p *Planner) GetReadySteps(planID string) ([]*runtime.PlanStep, error) {
	allSteps, err := p.store.ListPlanSteps(planID)
	if err != nil {
		return nil, err
	}

	completed := make(map[string]bool)
	for _, s := range allSteps {
		if s.Status == runtime.PlanStepStatusCompleted {
			completed[s.ID] = true
		}
	}

	var ready []*runtime.PlanStep
	for _, s := range allSteps {
		if s.Status != runtime.PlanStepStatusPending {
			continue
		}
		depsSatisfied := true
		for _, dep := range s.DependsOn {
			if !completed[dep] {
				depsSatisfied = false
				break
			}
		}
		if depsSatisfied {
			ready = append(ready, s)
		}
	}
	return ready, nil
}

// MarkStepCompleted marks a plan step as completed with the given result.
func (p *Planner) MarkStepCompleted(stepID, result string) error {
	step, err := p.store.GetPlanStep(stepID)
	if err != nil {
		return err
	}
	step.Status = runtime.PlanStepStatusCompleted
	step.Result = result
	now := p.now()
	step.CompletedAt = &now
	if err := p.store.UpdatePlanStep(step); err != nil {
		return err
	}
	p.log.Info("plan step completed", "step_id", stepID, "plan_id", step.PlanID)
	return nil
}

// MarkStepFailed marks a plan step as failed with the given error.
func (p *Planner) MarkStepFailed(stepID, errMsg string) error {
	step, err := p.store.GetPlanStep(stepID)
	if err != nil {
		return err
	}
	step.Status = runtime.PlanStepStatusFailed
	step.Error = errMsg
	now := p.now()
	step.CompletedAt = &now
	if err := p.store.UpdatePlanStep(step); err != nil {
		return err
	}
	p.log.Error("plan step failed", "step_id", stepID, "plan_id", step.PlanID, "error", errMsg)
	return nil
}

// Replan creates a new plan based on a failed plan, incorporating the
// failure reason. The original plan is marked as abandoned.
func (p *Planner) Replan(originalPlanID, reason string) (*runtime.Plan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	orig, err := p.store.GetPlan(originalPlanID)
	if err != nil {
		return nil, fmt.Errorf("get original plan: %w", err)
	}

	// Mark original as abandoned.
	orig.Status = runtime.PlanStatusAbandoned
	orig.UpdatedAt = p.now()
	if err := p.store.UpdatePlan(orig); err != nil {
		return nil, fmt.Errorf("mark original plan abandoned: %w", err)
	}

	// Create new plan.
	newPlan := runtime.NewPlan(runtime.NextID(), orig.ProjectID, orig.SessionID,
		fmt.Sprintf("replan: %s (original: %s)", orig.Description, reason), orig.Priority)
	if err := p.store.InsertPlan(newPlan); err != nil {
		return nil, fmt.Errorf("insert replan: %w", err)
	}

	// Copy steps from original, resetting statuses.
	origSteps, err := p.store.ListPlanSteps(originalPlanID)
	if err != nil {
		return nil, fmt.Errorf("list original steps: %w", err)
	}
	for _, os := range origSteps {
		newStep := runtime.NewPlanStep(runtime.NextID(), newPlan.ID, newPlan.ProjectID,
			os.Description, os.DependsOn)
		newStep.ToolID = os.ToolID
		newStep.Parameters = os.Parameters
		if err := p.store.InsertPlanStep(newStep); err != nil {
			return nil, fmt.Errorf("insert replan step: %w", err)
		}
	}

	p.log.Info("plan replanned", "original_plan_id", originalPlanID, "new_plan_id", newPlan.ID, "reason", reason)
	return newPlan, nil
}

// IsPlanComplete returns true if all steps in the plan are in a terminal state.
func (p *Planner) IsPlanComplete(planID string) (bool, error) {
	steps, err := p.store.ListPlanSteps(planID)
	if err != nil {
		return false, err
	}
	if len(steps) == 0 {
		return false, nil
	}
	for _, s := range steps {
		if !s.Status.IsTerminal() {
			return false, nil
		}
	}
	return true, nil
}

// PlanHasFailure returns true if any step in the plan has failed.
func (p *Planner) PlanHasFailure(planID string) (bool, error) {
	steps, err := p.store.ListPlanSteps(planID)
	if err != nil {
		return false, err
	}
	for _, s := range steps {
		if s.Status == runtime.PlanStepStatusFailed {
			return true, nil
		}
	}
	return false, nil
}

// validateSteps validates that all steps reference existing tools and have
// no circular dependencies.
func (p *Planner) validateSteps(steps []*runtime.PlanStep) error {
	// Check all tool IDs exist.
	for _, s := range steps {
		if s.ToolID != "" && p.toolReg.GetByID(s.ToolID) == nil {
			return fmt.Errorf("step %s references unknown tool %s: %w", s.ID, s.ToolID, tool.ErrInvalidTool)
		}
	}

	// Check for circular dependencies using topological sort.
	if err := detectCycles(steps); err != nil {
		return err
	}

	// Check that all depends_on references exist.
	stepIDs := make(map[string]bool)
	for _, s := range steps {
		stepIDs[s.ID] = true
	}
	for _, s := range steps {
		for _, dep := range s.DependsOn {
			if !stepIDs[dep] {
				return fmt.Errorf("step %s depends on unknown step %s", s.ID, dep)
			}
		}
	}

	return nil
}

// detectCycles detects circular dependencies using DFS-based cycle detection.
func detectCycles(steps []*runtime.PlanStep) error {
	// Build adjacency list: step ID -> list of step IDs it depends on.
	graph := make(map[string][]string)
	stepIDs := make(map[string]bool)
	for _, s := range steps {
		stepIDs[s.ID] = true
		graph[s.ID] = s.DependsOn
	}

	// Colors: 0 = unvisited, 1 = in progress, 2 = done.
	color := make(map[string]int)

	var dfs func(id string) error
	dfs = func(id string) error {
		if !stepIDs[id] {
			return nil
		}
		if color[id] == 1 {
			return fmt.Errorf("circular dependency detected involving step %s", id)
		}
		if color[id] == 2 {
			return nil
		}
		color[id] = 1
		for _, dep := range graph[id] {
			if err := dfs(dep); err != nil {
				return err
			}
		}
		color[id] = 2
		return nil
	}

	for _, s := range steps {
		if color[s.ID] == 0 {
			if err := dfs(s.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// containsAny returns true if any of the substrings are found in s.
func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// now returns the current time.
func (p *Planner) now() time.Time {
	return time.Now()
}

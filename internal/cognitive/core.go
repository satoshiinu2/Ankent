// Package cognitive implements the Cognitive Core: the central orchestrator
// that connects Identity, Memory, Motivation, Cognition, and Evaluation.
//
// The Cognitive Core decides how to handle each input: whether to respond
// conversationally, create a task for autonomous action, or trigger evaluation.
// It maintains the think → plan → act → evaluate cycle.
package cognitive

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/satoshiinu/ankent/internal/action"
	"github.com/satoshiinu/ankent/internal/cognition"
	"github.com/satoshiinu/ankent/internal/evaluation"
	"github.com/satoshiinu/ankent/internal/identity"
	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/motivation"
	"github.com/satoshiinu/ankent/internal/planner"
	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/sandbox"
	"github.com/satoshiinu/ankent/internal/session"
	"github.com/satoshiinu/ankent/internal/tool"
)

// Core is the cognitive orchestrator.
type Core struct {
	store      *runtime.Store
	provider   llm.Provider
	identity   *identity.Manager
	sessionMgr *session.Manager
	toolReg    *tool.Registry
	cognition  *cognition.Engine
	motivation *motivation.Engine
	evaluation *evaluation.Engine
	planner    *planner.Planner
	actionExec *action.ActionExecutor
}

// NewCore creates a Cognitive Core with all sub-components wired together.
func NewCore(store *runtime.Store, provider llm.Provider, identityMgr *identity.Manager, sessMgr *session.Manager) *Core {
	return &Core{
		store:      store,
		provider:   provider,
		identity:   identityMgr,
		sessionMgr: sessMgr,
	}
}

// ensureInitialized lazily initializes sub-engines.
func (c *Core) ensureInitialized() error {
	if c.cognition != nil {
		return nil
	}
	// Create tool registry with default tools.
	toolReg := tool.NewRegistry(c.store)
	for _, t := range tool.DefaultTools() {
		if err := toolReg.Register(t); err != nil {
			if errors.Is(err, tool.ErrDuplicateTool) {
				continue // already registered
			}
			return fmt.Errorf("register default tool: %w", err)
		}
	}
	c.toolReg = toolReg

	c.cognition = cognition.NewEngine(c.provider)
	c.motivation = motivation.NewEngine(c.store)
	c.evaluation = evaluation.NewEngine(c.provider, c.store)
	c.planner = planner.NewPlanner(c.store, c.toolReg, c.provider)

	// Wire up the Action Executor with a Process Backend for tool execution.
	workspacePath, _ := os.Getwd()
	sb := sandbox.NewProcessBackend()
	c.actionExec = action.NewActionExecutor(c.toolReg, sb, c.store, workspacePath)

	return nil
}

// HandleInput processes a user input through the cognitive cycle:
// think → plan → act → evaluate.
func (c *Core) HandleInput(ctx context.Context, sessionID, userInput string) (string, error) {
	if err := c.ensureInitialized(); err != nil {
		return "", fmt.Errorf("initialize core: %w", err)
	}

	id := c.identity.Get()
	if id == nil {
		return "", errors.New("identity not loaded")
	}

	// Build context window
	ctxWindow, err := c.sessionMgr.BuildContext(sessionID, renderIdentity(id), 8, 4000)
	if err != nil {
		return "", fmt.Errorf("build context: %w", err)
	}

	// Add user message to session
	if err := c.sessionMgr.AddMessage(sessionID, "user", userInput, ""); err != nil {
		return "", fmt.Errorf("add user message: %w", err)
	}

	// Think: use cognition to generate a response
	messages := []llm.Message{
		{Role: "user", Content: userInput},
	}

	resp, err := c.cognition.GenerateResponse(ctx, &runtime.Session{ID: sessionID, Title: ctxWindow.SessionID}, messages, nil)
	if err != nil {
		return "", fmt.Errorf("generate response: %w", err)
	}

	// Add assistant message to session
	if err := c.sessionMgr.AddMessage(sessionID, "assistant", resp.Content, ""); err != nil {
		return "", fmt.Errorf("add assistant message: %w", err)
	}

	// Evaluate conditionally
	trigger := determineTrigger(userInput, resp.Content)
	if evaluation.ShouldEvaluate(trigger, resp.Content) {
		score, feedback, err := c.evaluation.EvaluateResponse(resp.Content, userInput)
		if err != nil {
			// Evaluation failure should not block the response
			_ = score
			_ = feedback
		} else {
			c.evaluation.RecordExperience(
				"conversation",
				fmt.Sprintf("Response to user input (score: %.2f)", score),
				feedback,
				resp.Content,
				"",
				score,
				score,
				sessionID,
				"",
				"",
			)
		}
	}

	return resp.Content, nil
}

// RunAutonomousCycle performs one autonomous think → plan → act → evaluate
// cycle. Returns a summary of what was done.
func (c *Core) RunAutonomousCycle(ctx context.Context) (string, error) {
	if err := c.ensureInitialized(); err != nil {
		return "", fmt.Errorf("initialize core: %w", err)
	}

	// Check if autonomous activity should be triggered
	triggered, triggerType, err := c.motivation.ShouldTriggerAutonomous()
	if err != nil {
		return "", fmt.Errorf("check autonomous trigger: %w", err)
	}
	if !triggered {
		return "no autonomous activity triggered", nil
	}

	// Get active goals
	goals, err := c.store.ListActiveGoals()
	if err != nil {
		return "", fmt.Errorf("list active goals: %w", err)
	}

	if len(goals) == 0 {
		return "no active goals", nil
	}

	// Work on the highest priority goal
	goal := goals[0]

	// Think about the goal
	thinkingCtx := fmt.Sprintf("Goal: %s\nSource: %s\nPriority: %d\n\nThink about what action to take next to pursue this goal.", goal.Description, goal.Source, goal.Priority)
	thought, err := c.cognition.PlanThinking(ctx, thinkingCtx, nil)
	if err != nil {
		return "", fmt.Errorf("plan thinking: %w", err)
	}

	// Create a task to act on the goal
	task := runtime.NewTask(runtime.NextID(), "autonomous_goal", 5, []byte(thought.Content))
	if err := c.store.Insert(task); err != nil {
		return "", fmt.Errorf("insert task: %w", err)
	}

	// Record experience
	c.evaluation.RecordExperience(
		"reflection",
		fmt.Sprintf("Autonomous cycle for goal: %s", goal.Description),
		thought.Content,
		"",
		"",
		0.7,
		0.7,
		"",
		"",
		goal.ID,
	)

	return fmt.Sprintf("Autonomous cycle: pursued goal '%s' (trigger: %s)", goal.Description, triggerType), nil
}

// CheckBudget checks whether the given budget metric has remaining capacity.
func (c *Core) CheckBudget(scope, metric string) (bool, error) {
	limit, err := c.store.GetBudgetLimitByScopeMetric(scope, metric)
	if err != nil {
		if err == runtime.ErrTaskNotFound {
			return true, nil // no limit set = unlimited
		}
		return false, err
	}
	return limit.CurrentValue < limit.LimitValue, nil
}

// ConsumeBudget consumes budget capacity.
func (c *Core) ConsumeBudget(scope, metric string, delta int) error {
	limit, err := c.store.GetBudgetLimitByScopeMetric(scope, metric)
	if err != nil {
		return err
	}
	return c.store.IncrementBudget(limit.ID, delta)
}

// renderIdentity converts an Identity to a system prompt string.
func renderIdentity(id *identity.Identity) string {
	var sb strings.Builder
	sb.WriteString("You are " + id.Name + ".\n")
	sb.WriteString(id.SelfAwareness + "\n")
	sb.WriteString("Principles:\n")
	for _, p := range id.Principles {
		sb.WriteString("- " + p + "\n")
	}
	sb.WriteString("Values:\n")
	for _, v := range id.Values {
		sb.WriteString("- " + v + "\n")
	}
	sb.WriteString("Interests:\n")
	for _, i := range id.Interests {
		sb.WriteString("- " + i + "\n")
	}
	return sb.String()
}

// determineTrigger determines the evaluation trigger for a turn.
func determineTrigger(userInput, response string) evaluation.TriggerReason {
	// Simple heuristics - complex reasoning if input is long or contains
	// question words suggesting deep thought.
	if len(userInput) > 200 || len(response) > 500 {
		return evaluation.TriggerComplexReasoning
	}
	return evaluation.TriggerComplexReasoning // default: evaluate conversations
}

// HandleTaskResult processes a completed task result through evaluation.
func (c *Core) HandleTaskResult(task *runtime.Task) error {
	if err := c.ensureInitialized(); err != nil {
		return fmt.Errorf("initialize core: %w", err)
	}

	if task.Status != runtime.TaskStatusCompleted {
		return nil // only evaluate completed tasks
	}

	trigger := evaluation.TriggerTaskExecution
	if evaluation.ShouldEvaluate(trigger, string(task.Result)) {
		score, feedback, err := c.evaluation.EvaluateResponse(string(task.Result), string(task.Payload))
		if err != nil {
			return err
		}
		c.evaluation.RecordExperience(
			"task_result",
			fmt.Sprintf("Task %s result (score: %.2f)", task.ID, score),
			feedback,
			string(task.Result),
			"",
			score,
			score,
			"",
			"",
			"",
		)
	}
	return nil
}

// GetUnreadActivityCount returns the number of unread autonomous activity results.
func (c *Core) GetUnreadActivityCount() (int, error) {
	return c.store.CountUnreadAutonomousActivity()
}

// MotivationCreateGoal creates a new self-formed goal.
func (c *Core) MotivationCreateGoal(description, source string, priority int) (*runtime.Goal, error) {
	if c.motivation == nil {
		if err := c.ensureInitialized(); err != nil {
			return nil, err
		}
	}
	return c.motivation.CreateGoal(description, source, priority)
}

// MotivationListActiveGoals returns all active goals.
func (c *Core) MotivationListActiveGoals() ([]*runtime.Goal, error) {
	if c.motivation == nil {
		if err := c.ensureInitialized(); err != nil {
			return nil, err
		}
	}
	return c.motivation.ListActiveGoals()
}

// ListUnreadActivities returns unread autonomous activity results.
func (c *Core) ListUnreadActivities(limit int) ([]*runtime.AutonomousActivityResult, error) {
	return c.store.ListAutonomousActivityResults(true, limit)
}

// MarkActivityRead marks an autonomous activity result as read.
func (c *Core) MarkActivityRead(id string) error {
	return c.store.MarkAutonomousActivityRead(id)
}

// CreatePlan decomposes a user request into a Plan with executable steps.
func (c *Core) CreatePlan(request, projectID, sessionID string) (*runtime.Plan, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.Decompose(context.Background(), request, projectID, sessionID)
}

// GetPlan returns a plan by ID.
func (c *Core) GetPlan(planID string) (*runtime.Plan, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.GetPlan(planID)
}

// GetPlanSteps returns all steps for a plan.
func (c *Core) GetPlanSteps(planID string) ([]*runtime.PlanStep, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.GetPlanSteps(planID)
}

// GetReadySteps returns steps ready to execute for a plan.
func (c *Core) GetReadySteps(planID string) ([]*runtime.PlanStep, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.GetReadySteps(planID)
}

// MarkStepCompleted marks a plan step as completed.
func (c *Core) MarkStepCompleted(stepID, result string) error {
	if err := c.ensureInitialized(); err != nil {
		return fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.MarkStepCompleted(stepID, result)
}

// MarkStepFailed marks a plan step as failed.
func (c *Core) MarkStepFailed(stepID, errMsg string) error {
	if err := c.ensureInitialized(); err != nil {
		return fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.MarkStepFailed(stepID, errMsg)
}

// IsPlanComplete returns true if all steps in the plan are terminal.
func (c *Core) IsPlanComplete(planID string) (bool, error) {
	if err := c.ensureInitialized(); err != nil {
		return false, fmt.Errorf("initialize core: %w", err)
	}
	return c.planner.IsPlanComplete(planID)
}

// ExecutePlanStep executes a single plan step through the Action Executor.
// It marks the step as running, executes the tool, and (when no approval is
// required) waits for completion before updating the step status. If approval
// is required, the step is left running and the pending ToolCall is returned
// so the caller can arrange approval via ApproveExecution.
func (c *Core) ExecutePlanStep(planStepID string) (*runtime.ToolCall, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}

	step, err := c.store.GetPlanStep(planStepID)
	if err != nil {
		return nil, fmt.Errorf("get plan step: %w", err)
	}

	plan, err := c.planner.GetPlan(step.PlanID)
	if err != nil {
		return nil, fmt.Errorf("get plan: %w", err)
	}

	// Mark step as running.
	step.Status = runtime.PlanStepStatusRunning
	now := time.Now()
	step.StartedAt = &now
	if err := c.store.UpdatePlanStep(step); err != nil {
		return nil, fmt.Errorf("update plan step to running: %w", err)
	}

	// Execute through the Action Executor.
	call, err := c.actionExec.Execute(context.Background(), step.ToolID, step.Parameters, planStepID, plan.ProjectID)
	if err != nil {
		step.Status = runtime.PlanStepStatusFailed
		step.Error = err.Error()
		completedAt := time.Now()
		step.CompletedAt = &completedAt
		if uErr := c.store.UpdatePlanStep(step); uErr != nil {
			return nil, fmt.Errorf("execute plan step: %w; update step: %v", err, uErr)
		}
		return nil, fmt.Errorf("execute plan step: %w", err)
	}

	// If approval is required, leave the step running and return the pending call.
	if call.ApprovalStatus == runtime.ApprovalPending {
		return call, nil
	}

	// Wait for completion.
	final, err := c.actionExec.WaitFor(context.Background(), call.ID, 60*time.Second)
	if err != nil {
		step.Status = runtime.PlanStepStatusFailed
		step.Error = err.Error()
		completedAt := time.Now()
		step.CompletedAt = &completedAt
		if uErr := c.store.UpdatePlanStep(step); uErr != nil {
			return nil, fmt.Errorf("wait for plan step: %w; update step: %v", err, uErr)
		}
		return nil, fmt.Errorf("wait for plan step: %w", err)
	}

	// Update step based on result.
	if final.Status == runtime.ToolCallStatusCompleted {
		step.Status = runtime.PlanStepStatusCompleted
		step.Result = final.Result
	} else {
		step.Status = runtime.PlanStepStatusFailed
		step.Error = final.Error
	}
	step.CompletedAt = final.CompletedAt
	if err := c.store.UpdatePlanStep(step); err != nil {
		return nil, fmt.Errorf("update plan step with result: %w", err)
	}

	return final, nil
}

// ApproveExecution approves a pending-approval execution and starts it.
func (c *Core) ApproveExecution(id string) error {
	if err := c.ensureInitialized(); err != nil {
		return fmt.Errorf("initialize core: %w", err)
	}
	return c.actionExec.Approve(id)
}

// GetExecution returns a tool call (execution) by ID.
func (c *Core) GetExecution(id string) (*runtime.ToolCall, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.actionExec.GetExecution(id)
}

// ListExecutions returns tool calls, optionally filtered by status and project.
func (c *Core) ListExecutions(status runtime.ToolCallStatus, projectID string) ([]*runtime.ToolCall, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, fmt.Errorf("initialize core: %w", err)
	}
	return c.actionExec.ListExecutions(status, projectID)
}

// CancelExecution requests cancellation of a running execution by ID.
func (c *Core) CancelExecution(id string) error {
	if err := c.ensureInitialized(); err != nil {
		return fmt.Errorf("initialize core: %w", err)
	}
	return c.actionExec.Cancel(id)
}

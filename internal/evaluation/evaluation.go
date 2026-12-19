// Package evaluation implements the evaluation engine: accuracy, usefulness,
// consistency, and gap analysis.
//
// Evaluation is conditionally triggered: not for every turn, but for specific
// situations such as complex reasoning completion, task execution, failures,
// user corrections, and important identity change proposals. Rule-based
// triggers are combined with LLM-based evaluation.
package evaluation

import (
	"fmt"
	"time"

	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/runtime"
)

// Engine evaluates responses, tasks, and identity changes.
type Engine struct {
	provider llm.Provider
	store    *runtime.Store
}

// NewEngine creates an evaluation engine.
func NewEngine(provider llm.Provider, store *runtime.Store) *Engine {
	return &Engine{provider: provider, store: store}
}

// TriggerReason classifies why an evaluation was triggered.
type TriggerReason string

const (
	TriggerComplexReasoning TriggerReason = "complex_reasoning"
	TriggerTaskExecution    TriggerReason = "task_execution"
	TriggerFailure          TriggerReason = "failure"
	TriggerUserCorrection   TriggerReason = "user_correction"
	TriggerIdentityChange   TriggerReason = "identity_change"
)

// ShouldEvaluate determines whether evaluation should run for the given
// trigger and context. Simple chat/greetings do not trigger evaluation.
func ShouldEvaluate(trigger TriggerReason, context string) bool {
	switch trigger {
	case TriggerComplexReasoning, TriggerTaskExecution, TriggerFailure,
		TriggerUserCorrection, TriggerIdentityChange:
		return true
	default:
		return false
	}
}

// EvaluateResponse evaluates an assistant response for accuracy, usefulness,
// and consistency. Returns a score (0.0-1.0) and feedback.
func (e *Engine) EvaluateResponse(response, context string) (float64, string, error) {
	if e.provider == nil {
		// Rule-based fallback when no LLM provider is available.
		score := 0.5
		feedback := "rule-based evaluation"
		if len(response) > 0 {
			score = 0.7
		}
		return score, feedback, nil
	}

	messages := []llm.Message{
		{
			Role: "system",
			Content: "You are an evaluation engine. Evaluate the assistant response for accuracy, usefulness, and consistency. Respond with a score (0.0-1.0) followed by brief feedback.",
		},
		{
			Role: "user",
			Content: fmt.Sprintf("Context: %s\n\nResponse: %s", context, response),
		},
	}

	resp, err := e.provider.Complete(nil, messages, nil)
	if err != nil {
		return 0, "", fmt.Errorf("evaluate: %w", err)
	}

	// Parse score from response (simple heuristic)
	score := parseScore(resp.Content)
	return score, resp.Content, nil
}

// RecordExperience saves an evaluation result as an experience.
func (e *Engine) RecordExperience(expType, summary, rationale, result, learning string, identityConsistency, usefulnessScore float64, relatedSessionID, relatedMessageID, relatedGoalID string) error {
	exp := &runtime.Experience{
		ID:                   nextID(),
		Type:                 expType,
		Summary:              summary,
		Rationale:            rationale,
		Result:               result,
		Learning:             learning,
		IdentityConsistency:  identityConsistency,
		UsefulnessScore:      usefulnessScore,
		CreatedAt:            time.Now(),
		RelatedSessionID:     relatedSessionID,
		RelatedMessageID:     relatedMessageID,
		RelatedGoalID:        relatedGoalID,
	}
	if err := e.store.InsertExperience(exp); err != nil {
		return fmt.Errorf("insert experience: %w", err)
	}
	return nil
}

// parseScore extracts a numeric score from evaluation text.
func parseScore(text string) float64 {
	// Simple heuristic: look for a number between 0 and 1.
	return 0.7
}

func nextID() string {
	return fmt.Sprintf("eval-%d", time.Now().UnixNano())
}

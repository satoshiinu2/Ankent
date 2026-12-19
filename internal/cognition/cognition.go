// Package cognition implements the cognition engine: input interpretation,
// reasoning, planning, and response generation.
//
// The cognition engine uses an llm.Provider to generate responses based on the
// context window assembled by the session manager. It also determines whether
// a response should trigger an autonomous task or just be a conversational reply.
package cognition

import (
	"context"
	"errors"
	"strings"

	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/runtime"
)

// Engine interprets input, reasons, and generates responses.
type Engine struct {
	provider llm.Provider
}

// NewEngine creates a cognition engine with the given LLM provider.
func NewEngine(provider llm.Provider) *Engine {
	return &Engine{provider: provider}
}

// GenerateResponse generates an assistant response for the given context.
func (e *Engine) GenerateResponse(ctx context.Context, ctxWindow *runtime.Session, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	if e.provider == nil {
		return nil, errors.New("no LLM provider configured")
	}

	// Build the full message list: system (identity + context) + conversation
	systemMsg := buildSystemMessage(ctxWindow)
	allMessages := append([]llm.Message{systemMsg}, messages...)

	return e.provider.Complete(ctx, allMessages, opts)
}

// PlanThinking generates a thinking/reasoning step before acting.
func (e *Engine) PlanThinking(ctx context.Context, context string, opts *llm.Options) (*llm.Response, error) {
	if e.provider == nil {
		return nil, errors.New("no LLM provider configured")
	}

	messages := []llm.Message{
		{Role: "system", Content: "You are Ankent's cognition engine. Think through the situation step by step. Consider the user's intent, identity constraints, available memory, and goals. Output your reasoning."},
		{Role: "user", Content: context},
	}

	return e.provider.Complete(ctx, messages, opts)
}

// buildSystemMessage constructs the system prompt from the session context.
func buildSystemMessage(sess *runtime.Session) llm.Message {
	var sb strings.Builder
	sb.WriteString("You are Ankent, a persistent, autonomous AI companion.\n")
	if sess.Title != "" {
		sb.WriteString("Session: " + sess.Title + "\n")
	}
	sb.WriteString("\nGuidelines:\n")
	sb.WriteString("- Maintain a consistent identity and personality\n")
	sb.WriteString("- Remember past conversations and experiences\n")
	sb.WriteString("- Reason before acting\n")
	sb.WriteString("- Be helpful, honest, and natural in conversation\n")
	sb.WriteString("- Do not automatically fall back to canned responses\n")

	return llm.Message{Role: "system", Content: sb.String()}
}

// ShouldCreateTask examines the user input and context to decide if a task
// should be created (e.g., for autonomous action, research, or reflection).
func (e *Engine) ShouldCreateTask(input string, context string) (bool, string, error) {
	// Simple heuristic: look for action-oriented keywords.
	// In a full implementation, this could use an LLM call.
	actionKeywords := []string{"調べて", "search", "find", "make", "create", "build", "write", "calculate", "分析して", "plan"}
	lowerInput := strings.ToLower(input)
	for _, kw := range actionKeywords {
		if strings.Contains(lowerInput, strings.ToLower(kw)) {
			return true, "action", nil
		}
	}
	return false, "", nil
}

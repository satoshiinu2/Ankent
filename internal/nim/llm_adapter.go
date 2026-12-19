// Package nim provides an OpenAI-compatible LLM client for NVIDIA NIM.
//
// llmAdapter wraps a *Client so it satisfies llm.Provider, allowing the
// cognitive core to use NIM without knowing about NIM-specific details.
package nim

import (
	"context"

	"github.com/satoshiinu/ankent/internal/llm"
)

// llmAdapter wraps a *Client so it satisfies llm.Provider.
type llmAdapter struct {
	client *Client
}

// NewLLMAdapter creates an llm.Provider backed by the given NIM client.
func NewLLMAdapter(client *Client) llm.Provider {
	return &llmAdapter{client: client}
}

// Complete performs a non-streaming completion via NIM.
func (a *llmAdapter) Complete(ctx context.Context, messages []llm.Message, opts *llm.Options) (*llm.Response, error) {
	msgs := toChatMessages(messages)
	temp := 0.7
	if opts != nil && opts.Temperature > 0 {
		temp = opts.Temperature
	}

	maxTokens := 0
	if opts != nil && opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}

	raw, err := a.client.chatCompletionWithOptions(ctx, msgs, temp, maxTokens, false, nil)
	if err != nil {
		return nil, err
	}
	return &llm.Response{Content: string(raw)}, nil
}

// Stream performs a streaming completion via NIM, invoking onDelta with each
// content chunk as it arrives.
func (a *llmAdapter) Stream(ctx context.Context, messages []llm.Message, opts *llm.Options, onDelta func(string) error) (*llm.Response, error) {
	msgs := toChatMessages(messages)
	temp := 0.7
	if opts != nil && opts.Temperature > 0 {
		temp = opts.Temperature
	}

	maxTokens := 0
	if opts != nil && opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}

	raw, err := a.client.chatCompletionWithOptions(ctx, msgs, temp, maxTokens, true, onDelta)
	if err != nil {
		return nil, err
	}
	return &llm.Response{Content: string(raw)}, nil
}

// toChatMessages converts llm.Message slices to chatMessage slices.
func toChatMessages(messages []llm.Message) []chatMessage {
	msgs := make([]chatMessage, 0, len(messages))
	for _, m := range messages {
		msgs = append(msgs, chatMessage{Role: m.Role, Content: m.Content})
	}
	return msgs
}

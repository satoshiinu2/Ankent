// Package llm defines the LLM provider abstraction for Ankent.
//
// Providers are interchangeable inference backends (NVIDIA NIM, OpenAI, etc.
// ). The cognitive system depends only on this interface, so no component is
// coupled to a specific LLM provider.
package llm

import "context"

// Message is a single message in a conversation.
type Message struct {
	Role    string `json:"role"`    // "system", "user", "assistant"
	Content string `json:"content"`
}

// Options control generation behavior.
type Options struct {
	Temperature float64
	MaxTokens   int
	Stream      bool
}

// Response is the result of a completion call.
type Response struct {
	Content string
}

// Provider is the inference backend interface.
//
// Complete performs a single non-streaming completion.
// Stream performs a streaming completion, invoking onDelta with each content
// chunk as it arrives.
type Provider interface {
	Complete(ctx context.Context, messages []Message, opts *Options) (*Response, error)
	Stream(ctx context.Context, messages []Message, opts *Options, onDelta func(string) error) (*Response, error)
}

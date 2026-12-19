// Package nim implements an OpenAI-compatible LLM client for NVIDIA NIM.
//
// The client implements runtime.Executor so it can be registered with an
// Agent just like any other executor. NVIDIA-specific details are confined to
// this package; the Agent Runtime knows nothing about NIM.
package nim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/runtime"
)

// defaultBaseURL is the NVIDIA NIM OpenAI-compatible endpoint.
const defaultBaseURL = "https://integrate.api.nvidia.com/v1"

// Config holds NIM client configuration. All values come from environment
// variables; nothing is hardcoded except the default base URL.
type Config struct {
	APIKey    string
	Model     string
	BaseURL   string
	Timeout   time.Duration
	Stream    bool
	MaxTokens int
}

const defaultTimeout = 300 * time.Second

// LoadConfig reads configuration from environment variables.
func LoadConfig() Config {
	baseURL := os.Getenv("NVIDIA_BASE_URL")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")

	timeout := defaultTimeout
	if v := os.Getenv("NVIDIA_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			timeout = d
		}
	}

	stream := false
	if v := os.Getenv("NVIDIA_STREAM"); v != "" {
		stream = strings.EqualFold(v, "true") || v == "1"
	}

	maxTokens := 0
	if v := os.Getenv("NVIDIA_MAX_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxTokens = n
		}
	}

	return Config{
		APIKey:    os.Getenv("NVIDIA_API_KEY"),
		Model:     os.Getenv("NVIDIA_MODEL"),
		BaseURL:   baseURL,
		Timeout:   timeout,
		Stream:    stream,
		MaxTokens: maxTokens,
	}
}

// Client sends chat completion requests to an OpenAI-compatible API
// (NVIDIA NIM by default) and implements runtime.Executor.
type Client struct {
	config Config
	http   *http.Client
}

// NewClient creates a NIM client with the given configuration.
func NewClient(config Config) *Client {
	return &Client{
		config: config,
		http:   &http.Client{Timeout: config.Timeout},
	}
}

// Execute sends the task payload as a user message to the model and returns
// the assistant's reply as the result payload.
func (c *Client) Execute(ctx context.Context, task *runtime.Task) ([]byte, error) {
	messages := []chatMessage{{Role: "user", Content: string(task.Payload)}}
	return c.chatCompletion(ctx, messages, c.config.Stream, nil)
}

// chatCompletion sends a chat completion request to NIM and returns the
// assistant's reply content. When stream is true, onDelta is invoked for each
// content chunk as it arrives. Temperature defaults to 0.7; maxTokens uses the
// client config value.
func (c *Client) chatCompletion(ctx context.Context, messages []chatMessage, stream bool, onDelta func(string) error) ([]byte, error) {
	return c.chatCompletionWithOptions(ctx, messages, 0.7, 0, stream, onDelta)
}

// chatCompletionWithOptions sends a chat completion request with explicit
// temperature and maxTokens overrides. A maxTokens of 0 means "use client
// config".
func (c *Client) chatCompletionWithOptions(ctx context.Context, messages []chatMessage, temperature float64, maxTokens int, stream bool, onDelta func(string) error) ([]byte, error) {
	if c.config.APIKey == "" {
		return nil, errors.New("NVIDIA_API_KEY is not set")
	}

	body := map[string]interface{}{
		"model":       c.config.Model,
		"messages":    chatMessagesToMaps(messages),
		"temperature": temperature,
		"stream":      stream,
	}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	} else if c.config.MaxTokens > 0 {
		body["max_tokens"] = c.config.MaxTokens
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.BaseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.config.APIKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(raw))
	}

	if stream {
		return c.parseSSE(raw, onDelta)
	}

	return c.parseResponse(raw)
}

// completeWithOptions performs a non-streaming completion with the given
// temperature and maxTokens.
func (c *Client) completeWithOptions(ctx context.Context, messages []chatMessage, temperature float64, opts *llm.Options) ([]byte, error) {
	maxTokens := 0
	if opts != nil && opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}
	return c.chatCompletionWithOptions(ctx, messages, temperature, maxTokens, false, nil)
}

// streamWithOptions performs a streaming completion with the given
// temperature and maxTokens, invoking onDelta for each chunk.
func (c *Client) streamWithOptions(ctx context.Context, messages []chatMessage, temperature float64, maxTokens int, onDelta func(string) error) ([]byte, error) {
	return c.chatCompletionWithOptions(ctx, messages, temperature, maxTokens, true, onDelta)
}

// parseResponse parses a non-streaming chat completion response.
func (c *Client) parseResponse(raw []byte) ([]byte, error) {
	var parsed struct {
		Choices []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	if len(parsed.Choices) == 0 {
		return nil, errors.New("no choices in response")
	}

	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return nil, errors.New("empty content in response")
	}

	return []byte(content), nil
}

// parseSSE reads a Server-Sent Events response and accumulates the content
// deltas until [DONE] is received. When onDelta is non-nil, it is invoked for
// each content chunk.
func (c *Client) parseSSE(raw []byte, onDelta func(string) error) ([]byte, error) {
	var sb strings.Builder
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			if onDelta != nil {
				if err := onDelta(chunk.Choices[0].Delta.Content); err != nil {
					return nil, err
				}
			}
			sb.WriteString(chunk.Choices[0].Delta.Content)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read stream: %w", err)
	}

	content := strings.TrimSpace(sb.String())
	if content == "" {
		return nil, errors.New("empty content in streaming response")
	}

	return []byte(content), nil
}

// chatMessage is a single message in a chat completion request.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatMessagesToMaps converts chatMessage slices to the NIM request format.
func chatMessagesToMaps(messages []chatMessage) []map[string]string {
	msgs := make([]map[string]string, 0, len(messages))
	for _, m := range messages {
		msgs = append(msgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	return msgs
}

// Compile-time interface check.
var _ runtime.Executor = (*Client)(nil)

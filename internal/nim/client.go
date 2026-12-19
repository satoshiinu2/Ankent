// Package nim implements an OpenAI-compatible LLM client for NVIDIA NIM.
//
// The client implements runtime.Executor so it can be registered with an
// Agent just like any other executor. NVIDIA-specific details are confined to
// this package; the Agent Runtime knows nothing about NIM.
package nim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// defaultBaseURL is the NVIDIA NIM OpenAI-compatible endpoint.
const defaultBaseURL = "https://integrate.api.nvidia.com/v1"

// Config holds NIM client configuration. All values come from environment
// variables; nothing is hardcoded except the default base URL.
type Config struct {
	APIKey  string
	Model   string
	BaseURL string
}

// LoadConfig reads configuration from environment variables.
func LoadConfig() Config {
	baseURL := os.Getenv("NVIDIA_BASE_URL")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")

	return Config{
		APIKey:  os.Getenv("NVIDIA_API_KEY"),
		Model:   os.Getenv("NVIDIA_MODEL"),
		BaseURL: baseURL,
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
		http:   &http.Client{Timeout: 60 * time.Second},
	}
}

// Execute sends the task payload as a user message to the model and returns
// the assistant's reply as the result payload.
func (c *Client) Execute(ctx context.Context, task *runtime.Task) ([]byte, error) {
	if c.config.APIKey == "" {
		return nil, errors.New("NVIDIA_API_KEY is not set")
	}

	body := map[string]interface{}{
		"model":       c.config.Model,
		"messages":    []map[string]string{{"role": "user", "content": string(task.Payload)}},
		"temperature": 0.7,
		"max_tokens":  1000,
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

// Compile-time interface check.
var _ runtime.Executor = (*Client)(nil)

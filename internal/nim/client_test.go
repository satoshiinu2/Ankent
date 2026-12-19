package nim

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

func TestClientExecuteSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want %s", r.Method, http.MethodPost)
		}
		if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Bearer ") {
			t.Errorf("missing Bearer authorization header")
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content-type = %q, want %q", got, "application/json")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"hello world"}}]}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", Model: "test-model", BaseURL: srv.URL}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("say hello"))
	result, err := client.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if string(result) != "hello world" {
		t.Errorf("result = %q, want %q", string(result), "hello world")
	}
}

func TestClientExecuteNoAPIKey(t *testing.T) {
	config := Config{Model: "test-model", BaseURL: "http://localhost"}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(context.Background(), task); err == nil {
		t.Fatal("expected error when API key is missing")
	}
}

func TestClientExecuteEmptyContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":""}}]}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", BaseURL: srv.URL}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(context.Background(), task); err == nil {
		t.Fatal("expected error for empty content")
	}
}

func TestClientExecuteNoChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[]}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", BaseURL: srv.URL}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(context.Background(), task); err == nil {
		t.Fatal("expected error for no choices")
	}
}

func TestClientExecuteHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"invalid API key"}}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "bad-key", BaseURL: srv.URL}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(context.Background(), task); err == nil {
		t.Fatal("expected error for HTTP 401")
	}
}

func TestClientExecuteContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", BaseURL: srv.URL}
	client := NewClient(config)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(ctx, task); err == nil {
		t.Fatal("expected context cancellation error")
	}
}

func TestClientSendCorrectPayload(t *testing.T) {
	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", Model: "my-model", BaseURL: srv.URL}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("prompt text"))
	if _, err := client.Execute(context.Background(), task); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(received), &parsed); err != nil {
		t.Fatalf("parse request body: %v", err)
	}
	if parsed["model"] != "my-model" {
		t.Errorf("model = %v, want %q", parsed["model"], "my-model")
	}
}

func TestClientExecuteStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":"Hello"},"index":0}]}
`)
		_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":" world"},"index":0}]}
`)
		_, _ = io.WriteString(w, `data: [DONE]
`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", BaseURL: srv.URL, Stream: true}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("say hello"))
	result, err := client.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if string(result) != "Hello world" {
		t.Errorf("result = %q, want %q", string(result), "Hello world")
	}
}

func TestClientExecuteStreamingEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: [DONE]
`)
	}))
	defer srv.Close()

	config := Config{APIKey: "test-key", BaseURL: srv.URL, Stream: true}
	client := NewClient(config)

	task := runtime.NewTask("t1", "nim", 1, []byte("x"))
	if _, err := client.Execute(context.Background(), task); err == nil {
		t.Fatal("expected error for empty streaming response")
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	os.Unsetenv("NVIDIA_BASE_URL")
	os.Unsetenv("NVIDIA_API_KEY")
	os.Unsetenv("NVIDIA_MODEL")
	os.Unsetenv("NVIDIA_TIMEOUT")
	os.Unsetenv("NVIDIA_STREAM")
	os.Unsetenv("NVIDIA_MAX_TOKENS")

	config := LoadConfig()
	if config.BaseURL != "https://integrate.api.nvidia.com/v1" {
		t.Errorf("BaseURL = %q, want %q", config.BaseURL, "https://integrate.api.nvidia.com/v1")
	}
	if config.APIKey != "" {
		t.Errorf("APIKey = %q, want empty", config.APIKey)
	}
	if config.Model != "" {
		t.Errorf("Model = %q, want empty", config.Model)
	}
	if config.Timeout != defaultTimeout {
		t.Errorf("Timeout = %v, want %v", config.Timeout, defaultTimeout)
	}
	if config.Stream {
		t.Errorf("Stream = %v, want false", config.Stream)
	}
	if config.MaxTokens != 0 {
		t.Errorf("MaxTokens = %v, want 0", config.MaxTokens)
	}
}

func TestLoadConfigTimeoutFromEnv(t *testing.T) {
	os.Unsetenv("NVIDIA_TIMEOUT")
	os.Setenv("NVIDIA_TIMEOUT", "45s")

	config := LoadConfig()
	if config.Timeout != 45*time.Second {
		t.Errorf("Timeout = %v, want 45s", config.Timeout)
	}
}

func TestLoadConfigStreamFromEnv(t *testing.T) {
	os.Unsetenv("NVIDIA_STREAM")
	os.Setenv("NVIDIA_STREAM", "true")

	config := LoadConfig()
	if !config.Stream {
		t.Errorf("Stream = %v, want true", config.Stream)
	}
}

func TestLoadConfigMaxTokensFromEnv(t *testing.T) {
	os.Unsetenv("NVIDIA_MAX_TOKENS")
	os.Setenv("NVIDIA_MAX_TOKENS", "512")

	config := LoadConfig()
	if config.MaxTokens != 512 {
		t.Errorf("MaxTokens = %v, want 512", config.MaxTokens)
	}
}

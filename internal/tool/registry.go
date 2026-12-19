// Package tool implements the Tool Registry: manages available tools, their
// signatures, permissions, and LLM-aware tool definitions. The registry is
// provider-agnostic and does not execute tools itself; execution is handled
// by the Action Executor (Phase 8) and Sandbox (Phase 8).
package tool

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/satoshiinu/ankent/internal/runtime"
)

var (
	// ErrInvalidTool is returned when a tool definition is invalid.
	ErrInvalidTool = fmt.Errorf("invalid tool")
	// ErrDuplicateTool is returned when a tool with the same name already exists.
	ErrDuplicateTool = fmt.Errorf("duplicate tool")
)

// Permission zones for workspace access control.
const (
	ZoneProject         = "project"          // within project workspace: no per-op approval
	ZoneProjectExternal = "project_external" // outside project but within home: approval required
	ZoneDestructive     = "destructive"      // destructive operations: always requires approval
)

// ToolJSONSchema is a JSON Schema for a tool's input parameters.
type ToolJSONSchema map[string]interface{}

// Registry manages available tools, their signatures, permissions, and
// LLM-aware tool definitions. Tools are registered by name and can be
// discovered by the LLM for planning and execution.
type Registry struct {
	store *runtime.Store
	tools map[string]*runtime.Tool // by name
	mu    sync.RWMutex
	log   *slog.Logger
}

// NewRegistry creates a Tool Registry backed by the given store.
func NewRegistry(store *runtime.Store) *Registry {
	return &Registry{
		store: store,
		tools: make(map[string]*runtime.Tool),
		log:   slog.Default(),
	}
}

// Register registers a tool in the registry and persists it to the store.
// It validates the tool definition before registration and rejects invalid
// or duplicate tools.
func (r *Registry) Register(tool *runtime.Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := ValidateTool(tool); err != nil {
		name := "<nil>"
		if tool != nil {
			name = tool.Name
		}
		return fmt.Errorf("register tool %q: %w", name, err)
	}

	// Check for duplicate by name (already holding write lock).
	if existing := r.tools[tool.Name]; existing != nil {
		return fmt.Errorf("register tool %q: %w", tool.Name, ErrDuplicateTool)
	}

	if err := r.store.InsertTool(tool); err != nil {
		return fmt.Errorf("register tool %q: %w", tool.Name, err)
	}
	r.tools[tool.Name] = tool
	r.log.Info("tool registered", "name", tool.Name, "destructive", tool.Destructive, "sandbox", tool.SandboxRequired)
	return nil
}

// ValidateTool checks that a tool definition is well-formed. It returns
// ErrInvalidTool if any required field is missing or malformed.
func ValidateTool(tool *runtime.Tool) error {
	if tool == nil {
		return fmt.Errorf("tool is nil: %w", ErrInvalidTool)
	}
	if tool.ID == "" {
		return fmt.Errorf("tool ID is empty: %w", ErrInvalidTool)
	}
	if tool.Name == "" {
		return fmt.Errorf("tool name is empty: %w", ErrInvalidTool)
	}
	if tool.Description == "" {
		return fmt.Errorf("tool description is empty: %w", ErrInvalidTool)
	}
	if tool.InputSchema != "" {
		var schema map[string]interface{}
		if err := json.Unmarshal([]byte(tool.InputSchema), &schema); err != nil {
			return fmt.Errorf("invalid input_schema JSON: %w", ErrInvalidTool)
		}
	}
	if tool.OutputSchema != "" {
		var schema map[string]interface{}
		if err := json.Unmarshal([]byte(tool.OutputSchema), &schema); err != nil {
			return fmt.Errorf("invalid output_schema JSON: %w", ErrInvalidTool)
		}
	}
	return nil
}

// Get returns the tool with the given name, or nil if not found.
func (r *Registry) Get(name string) *runtime.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.tools[name]
}

// GetByID returns the tool with the given ID, or nil if not found.
func (r *Registry) GetByID(id string) *runtime.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, t := range r.tools {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// List returns all registered tools.
func (r *Registry) List() []*runtime.Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tools := make([]*runtime.Tool, 0, len(r.tools))
	for _, t := range r.tools {
		tools = append(tools, t)
	}
	return tools
}

// LoadFromStore loads all tools from the persistent store into the registry.
func (r *Registry) LoadFromStore() error {
	tools, err := r.store.ListTools()
	if err != nil {
		return fmt.Errorf("load tools from store: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools = make(map[string]*runtime.Tool, len(tools))
	for _, t := range tools {
		r.tools[t.Name] = t
	}
	r.log.Info("tools loaded from store", "count", len(tools))
	return nil
}

// LLMDefinition returns an LLM-ready tool definition (function calling format)
// for the given tool. This is suitable for passing to an LLM provider that
// supports tool use / function calling.
func LLMDefinition(tool *runtime.Tool) map[string]interface{} {
	def := map[string]interface{}{
		"name":        tool.Name,
		"description": tool.Description,
	}
	if tool.InputSchema != "" {
		var schema map[string]interface{}
		if err := json.Unmarshal([]byte(tool.InputSchema), &schema); err == nil {
			def["parameters"] = schema
		} else {
			// Fallback: empty parameters schema.
			def["parameters"] = map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			}
		}
	} else {
		def["parameters"] = map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		}
	}
	return def
}

// LLMDefinitions returns LLM-ready definitions for all registered tools.
func (r *Registry) LLMDefinitions() []map[string]interface{} {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]map[string]interface{}, 0, len(r.tools))
	for _, t := range r.tools {
		defs = append(defs, LLMDefinition(t))
	}
	return defs
}

// CheckPermission determines whether a tool call is allowed in the given
// zone without additional user approval, or whether approval is required.
//
// Returns (allowedWithoutApproval, approvalRequired, error).
func (r *Registry) CheckPermission(tool *runtime.Tool, zone string) (bool, bool, error) {
	switch zone {
	case ZoneProject:
		// Normal development within project workspace: no per-op approval.
		// Destructive tools still need approval even in project zone.
		if tool.Destructive {
			return false, true, nil
		}
		return true, false, nil
	case ZoneProjectExternal:
		// Outside project workspace: explicit approval required per operation.
		return false, true, nil
	case ZoneDestructive:
		// Destructive operations: always requires explicit approval.
		return false, true, nil
	default:
		return false, true, fmt.Errorf("unknown zone: %s", zone)
	}
}

// ClassifyZone classifies a file path into a permission zone based on the
// project's workspace path. Returns one of ZoneProject, ZoneProjectExternal,
// or ZoneDestructive.
func ClassifyZone(path, workspacePath string) string {
	if workspacePath != "" && strings.HasPrefix(path, workspacePath) {
		return ZoneProject
	}
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") {
		return ZoneProjectExternal
	}
	return ZoneProjectExternal
}

// DefaultTools returns a set of built-in tool definitions for common
// development operations. These are registered by NewDefaultRegistry.
func DefaultTools() []*runtime.Tool {
	return []*runtime.Tool{
		runtime.NewTool(runtime.NextID(), "file_read", "Read the contents of a file",
			`{"type":"object","properties":{"path":{"type":"string","description":"File path to read"}},"required":["path"]}`,
			`{"type":"object","properties":{"content":{"type":"string","description":"File contents"}},"required":["content"]}`,
			[]string{runtime.PermFileRead}, false, false),
		runtime.NewTool(runtime.NextID(), "file_write", "Write content to a file (create or overwrite)",
			`{"type":"object","properties":{"path":{"type":"string","description":"File path to write"},"content":{"type":"string","description":"Content to write"}},"required":["path","content"]}`,
			`{"type":"object","properties":{"written":{"type":"boolean","description":"Whether the write succeeded"}},"required":["written"]}`,
			[]string{runtime.PermFileWrite}, false, false),
		runtime.NewTool(runtime.NextID(), "file_delete", "Delete a file",
			`{"type":"object","properties":{"path":{"type":"string","description":"File path to delete"}},"required":["path"]}`,
			`{"type":"object","properties":{"deleted":{"type":"boolean","description":"Whether the deletion succeeded"}},"required":["deleted"]}`,
			[]string{runtime.PermFileDelete}, false, true),
		runtime.NewTool(runtime.NextID(), "code_exec", "Execute a command or script in a sandbox",
			`{"type":"object","properties":{"command":{"type":"string","description":"Command to execute"},"workdir":{"type":"string","description":"Working directory"}},"required":["command"]}`,
			`{"type":"object","properties":{"stdout":{"type":"string","description":"Standard output"},"stderr":{"type":"string","description":"Standard error"},"exit_code":{"type":"integer","description":"Exit code"}},"required":["stdout","stderr","exit_code"]}`,
			[]string{runtime.PermProcessExec}, true, false),
		runtime.NewTool(runtime.NextID(), "network_request", "Make an HTTP request to an external endpoint",
			`{"type":"object","properties":{"url":{"type":"string","description":"URL to request"},"method":{"type":"string","description":"HTTP method"},"body":{"type":"string","description":"Request body"}},"required":["url"]}`,
			`{"type":"object","properties":{"status_code":{"type":"integer","description":"HTTP status code"},"body":{"type":"string","description":"Response body"}},"required":["status_code","body"]}`,
			[]string{runtime.PermNetwork}, true, false),
	}
}

// NewDefaultRegistry creates a registry pre-loaded with default tools.
func NewDefaultRegistry(store *runtime.Store) *Registry {
	r := NewRegistry(store)
	if err := r.LoadFromStore(); err != nil {
		r.log.Warn("failed to load tools from store", "error", err)
	}
	for _, t := range DefaultTools() {
		if err := r.Register(t); err != nil {
			if errors.Is(err, ErrDuplicateTool) {
				continue // already registered
			}
			r.log.Warn("failed to register default tool", "name", t.Name, "error", err)
		}
	}
	return r
}

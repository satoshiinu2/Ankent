// Package action implements execution policy: permission zone classification,
// approval gating, and access control for tool execution.
package action

import (
	"encoding/json"
	"fmt"

	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/tool"
)

// Policy governs whether a tool call may execute, and whether it requires
// user approval first.
type Policy struct {
	// WorkspacePath is the root of the project workspace. Paths within it are
	// ZoneProject; paths outside are ZoneProjectExternal.
	WorkspacePath string

	// Reg is the tool registry, used for permission checks.
	Reg *tool.Registry
}

// Check classifies the call into a permission zone and determines whether user
// approval is required before execution.
func (p *Policy) Check(toolDef *runtime.Tool, parameters string) (zone string, approvalRequired bool, err error) {
	if toolDef == nil {
		return "", false, fmt.Errorf("tool is nil")
	}
	if p.Reg == nil {
		return "", false, fmt.Errorf("tool registry is nil")
	}

	// Destructive tools always require approval and are ZoneDestructive.
	if toolDef.Destructive {
		return tool.ZoneDestructive, true, nil
	}

	// Extract path/workdir from parameters for zone classification.
	path := extractPath(parameters)
	zone = tool.ClassifyZone(path, p.WorkspacePath)

	allowed, approval, err := p.Reg.CheckPermission(toolDef, zone)
	if err != nil {
		return "", false, fmt.Errorf("permission check: %w", err)
	}
	if !allowed {
		return zone, true, nil
	}
	return zone, approval, nil
}

// extractPath attempts to extract a file path from the parameters JSON.
// It looks for "path" or "workdir" keys.
func extractPath(parameters string) string {
	if parameters == "" {
		return ""
	}
	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(parameters), &raw); err != nil {
		return ""
	}
	for _, key := range []string{"path", "workdir", "file"} {
		if v, ok := raw[key]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

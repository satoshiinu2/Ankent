// Package sandbox defines the common sandbox execution interface and provides
// a Process Backend implementation. Container and VM backends are designed
// (interface + config structures) but not yet implemented; they are clearly
// marked as such and are never presented as available.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// SecurityLevel describes the strength of isolation a sandbox backend provides.
type SecurityLevel string

const (
	// SecurityLevelNone means the backend provides no meaningful isolation.
	SecurityLevelNone SecurityLevel = "none"
	// SecurityLevelProcess means the backend provides process-level isolation
	// (e.g., separate process, limited resource controls) but not strong
	// security isolation. A compromised process could potentially escape.
	SecurityLevelProcess SecurityLevel = "process"
	// SecurityLevelContainer means the backend provides container-level
	// isolation (namespaces, cgroups, seccomp) but not a full VM boundary.
	SecurityLevelContainer SecurityLevel = "container"
	// SecurityLevelVM means the backend provides full virtual-machine
	// isolation with a strong security boundary.
	SecurityLevelVM SecurityLevel = "vm"
)

// Backend is the common sandbox execution interface. Implementations are
// exchangeable; each documents its own security guarantees.
type Backend interface {
	// ID returns a stable identifier for this backend.
	ID() string
	// SecurityLevel returns the isolation strength this backend provides.
	SecurityLevel() SecurityLevel
	// Execute runs the given spec and returns a result. The context may be
	// used to enforce timeouts and cancellation.
	Execute(ctx context.Context, spec *Spec) (*Result, error)
	// Cancel requests cancellation of a running execution by ID. Returns
	// ErrNotFound if no such execution is running.
	Cancel(id string) error
	// IsRunning returns true if an execution with the given ID is in progress.
	IsRunning(id string) bool
}

// Spec describes a single sandboxed execution.
type Spec struct {
	ID        string
	ToolID    string
	Command   string
	Args      []string
	WorkDir   string
	Env       []string
	Timeout   time.Duration

	// Resource limits (best-effort; enforced where the backend supports it).
	MaxMemoryMB int
	MaxCPUTime  time.Duration
}

// Result is the outcome of a sandboxed execution.
type Result struct {
	ID          string
	Status      ToolCallStatus
	Stdout      string
	Stderr      string
	ExitCode    int
	StartedAt   *time.Time
	CompletedAt *time.Time
	Error       string
	Backend     string
}

// ToolCallStatus mirrors runtime.ToolCallStatus so the sandbox package does not
// import runtime (avoiding an import cycle: runtime -> sandbox is not allowed).
type ToolCallStatus string

const (
	ToolCallStatusPending   ToolCallStatus = "pending"
	ToolCallStatusRunning   ToolCallStatus = "running"
	ToolCallStatusCompleted ToolCallStatus = "completed"
	ToolCallStatusFailed    ToolCallStatus = "failed"
	ToolCallStatusCancelled ToolCallStatus = "cancelled"
)

// terminal reports whether the status is terminal.
func (s ToolCallStatus) IsTerminal() bool {
	return s == ToolCallStatusCompleted || s == ToolCallStatusFailed || s == ToolCallStatusCancelled
}

// ErrNotFound is returned when an execution ID is not known to the backend.
var ErrNotFound = errors.New("execution not found")

// ErrNotImplemented is returned by backends that are designed but not built.
var ErrNotImplemented = errors.New("backend not implemented")

// NewResult creates a pending result for the given spec.
func NewResult(id, backend string) *Result {
	now := time.Now()
	return &Result{
		ID:         id,
		Status:     ToolCallStatusPending,
		StartedAt:  &now,
		Backend:    backend,
	}
}

// ---- Process Backend ----

// ProcessBackend executes commands as child processes using os/exec. It
// provides process-level isolation only: it is NOT a strong security
// boundary. A malicious or compromised process may be able to escape the
// working directory or access host resources. Use only for trusted commands
// or when stronger isolation is not required.
type ProcessBackend struct {
	mu      sync.Mutex
	running map[string]*runningProc
	log     *slog.Logger
}

type runningProc struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

// NewProcessBackend creates a Process Backend.
func NewProcessBackend() *ProcessBackend {
	return &ProcessBackend{
		running: make(map[string]*runningProc),
		log:     slog.Default(),
	}
}

// ID returns the backend identifier.
func (b *ProcessBackend) ID() string { return "process" }

// SecurityLevel returns Process-level isolation.
func (b *ProcessBackend) SecurityLevel() SecurityLevel { return SecurityLevelProcess }

// Execute runs the spec as a child process. Timeout is enforced via the
// context; cancellation is propagated to the child process.
func (b *ProcessBackend) Execute(ctx context.Context, spec *Spec) (*Result, error) {
	result := NewResult(spec.ID, b.ID())
	result.Status = ToolCallStatusRunning

	ctx, cancel := context.WithCancel(ctx)

	// Apply timeout if specified.
	if spec.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
	}
	defer cancel()

	proc := &runningProc{cmd: nil, cancel: cancel}
	b.mu.Lock()
	b.running[spec.ID] = proc
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.running, spec.ID)
		b.mu.Unlock()
	}()

	cmd := exec.CommandContext(ctx, spec.Command, spec.Args...)
	cmd.Dir = spec.WorkDir
	if len(spec.Env) > 0 {
		cmd.Env = append(os.Environ(), spec.Env...)
	} else {
		cmd.Env = os.Environ()
	}
	proc.cmd = cmd

	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	started := time.Now()
	result.StartedAt = &started

	err := cmd.Run()
	completed := time.Now()
	result.CompletedAt = &completed

	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	if ctx.Err() == context.Canceled {
		result.Status = ToolCallStatusCancelled
		result.Error = "execution cancelled"
		return result, nil
	}
	if ctx.Err() == context.DeadlineExceeded {
		result.Status = ToolCallStatusFailed
		result.Error = "execution timed out"
		return result, nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
		}
		result.Status = ToolCallStatusFailed
		result.Error = err.Error()
		return result, nil
	}

	result.ExitCode = 0
	result.Status = ToolCallStatusCompleted
	return result, nil
}

// Cancel requests cancellation of a running execution by ID.
func (b *ProcessBackend) Cancel(id string) error {
	b.mu.Lock()
	proc, ok := b.running[id]
	b.mu.Unlock()
	if !ok {
		return ErrNotFound
	}
	proc.cancel()
	return nil
}

// IsRunning returns true if an execution with the given ID is in progress.
func (b *ProcessBackend) IsRunning(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.running[id]
	return ok
}

// ValidateWorkDir returns an error if the working directory is empty or
// refers to a path that looks like an escape attempt (absolute paths outside
// a declared root are the caller's responsibility to validate via policy).
func ValidateWorkDir(workdir string) error {
	if workdir == "" {
		return errors.New("workdir is empty")
	}
	if !filepath.IsAbs(workdir) {
		return errors.New("workdir must be an absolute path")
	}
	return nil
}

// SanitizeEnv removes environment variables that could leak secrets. Callers
// should pass only the variables they intentionally want to forward.
func SanitizeEnv(env []string) []string {
	blocked := map[string]bool{
		"NVIDIA_API_KEY": true,
		"ANIM_API_KEY":   true,
		"SECRET":         true,
		"PASSWORD":       true,
		"TOKEN":          true,
	}
	var out []string
	for _, e := range env {
		parts := strings.SplitN(e, "=", 2)
		key := parts[0]
		if blocked[key] {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ---- Container Backend (designed, not implemented) ----

// ContainerConfig holds configuration for a Container Backend.
type ContainerConfig struct {
	Runtime   string // e.g. "docker", "podman", "containerd"
	Image     string
	Network   string // e.g. "none", "host", "bridge"
	ReadOnlyRoot bool
	MemoryLimit  string // e.g. "256m"
	CPUQuota     string // e.g. "50000"
}

// ContainerBackend executes commands inside a container. Not yet implemented;
// Execute returns ErrNotImplemented. This type exists to document the
// intended interface and configuration shape for Phase 8+ work.
type ContainerBackend struct {
	config ContainerConfig
}

// NewContainerBackend creates a Container Backend descriptor. It does not
// actually execute anything; calling Execute returns ErrNotImplemented.
func NewContainerBackend(config ContainerConfig) *ContainerBackend {
	return &ContainerBackend{config: config}
}

// ID returns the backend identifier.
func (b *ContainerBackend) ID() string { return "container" }

// SecurityLevel returns Container-level isolation.
func (b *ContainerBackend) SecurityLevel() SecurityLevel { return SecurityLevelContainer }

// Execute is not implemented for the Container Backend.
func (b *ContainerBackend) Execute(ctx context.Context, spec *Spec) (*Result, error) {
	return nil, fmt.Errorf("container backend not implemented: %w", ErrNotImplemented)
}

// Cancel is not implemented for the Container Backend.
func (b *ContainerBackend) Cancel(id string) error {
	return fmt.Errorf("container backend not implemented: %w", ErrNotImplemented)
}

// IsRunning always returns false for the unimplemented Container Backend.
func (b *ContainerBackend) IsRunning(id string) bool { return false }

// ---- VM Backend (designed, not implemented) ->

// VMConfig holds configuration for a VM Backend.
type VMConfig struct {
	Hypervisor string // e.g. "kvm", "virtualbox", "vmware"
	Image      string
	MemoryMB   int
	CPUs       int
}

// VMBackend executes commands inside a virtual machine. Not yet implemented;
// Execute returns ErrNotImplemented. This type exists to document the
// intended interface and configuration shape for Phase 8+ work.
type VMBackend struct {
	config VMConfig
}

// NewVMBackend creates a VM Backend descriptor. It does not actually execute
// anything; calling Execute returns ErrNotImplemented.
func NewVMBackend(config VMConfig) *VMBackend {
	return &VMBackend{config: config}
}

// ID returns the backend identifier.
func (b *VMBackend) ID() string { return "vm" }

// SecurityLevel returns VM-level isolation.
func (b *VMBackend) SecurityLevel() SecurityLevel { return SecurityLevelVM }

// Execute is not implemented for the VM Backend.
func (b *VMBackend) Execute(ctx context.Context, spec *Spec) (*Result, error) {
	return nil, fmt.Errorf("vm backend not implemented: %w", ErrNotImplemented)
}

// Cancel is not implemented for the VM Backend.
func (b *VMBackend) Cancel(id string) error {
	return fmt.Errorf("vm backend not implemented: %w", ErrNotImplemented)
}

// IsRunning always returns false for the unimplemented VM Backend.
func (b *VMBackend) IsRunning(id string) bool { return false }

// Ensure Backend implementations satisfy the interface at compile time.
var _ Backend = (*ProcessBackend)(nil)
var _ Backend = (*ContainerBackend)(nil)
var _ Backend = (*VMBackend)(nil)

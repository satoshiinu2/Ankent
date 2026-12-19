package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProcessBackendExecute(t *testing.T) {
	b := NewProcessBackend()
	ctx := context.Background()

	spec := &Spec{
		ID:      "exec-1",
		Command: "echo",
		Args:    []string{"hello world"},
		Timeout: 10 * time.Second,
	}

	result, err := b.Execute(ctx, spec)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.ID != "exec-1" {
		t.Errorf("result id = %q, want %q", result.ID, "exec-1")
	}
	if result.Status != ToolCallStatusCompleted {
		t.Errorf("status = %v, want %v", result.Status, ToolCallStatusCompleted)
	}
	if result.ExitCode != 0 {
		t.Errorf("exit code = %d, want 0", result.ExitCode)
	}
	if result.Stdout != "hello world\n" {
		t.Errorf("stdout = %q, want %q", result.Stdout, "hello world\n")
	}
	if result.Backend != "process" {
		t.Errorf("backend = %q, want %q", result.Backend, "process")
	}
	if result.StartedAt == nil || result.CompletedAt == nil {
		t.Error("started_at and completed_at should be set")
	}
}

func TestProcessBackendCommandNotFound(t *testing.T) {
	b := NewProcessBackend()
	ctx := context.Background()

	spec := &Spec{
		ID:      "exec-2",
		Command: "this-command-does-not-exist-12345",
		Args:    []string{},
		Timeout: 10 * time.Second,
	}

	result, err := b.Execute(ctx, spec)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Status != ToolCallStatusFailed {
		t.Errorf("status = %v, want %v", result.Status, ToolCallStatusFailed)
	}
	if result.ExitCode == 0 {
		t.Error("expected non-zero exit code for missing command")
	}
}

func TestProcessBackendTimeout(t *testing.T) {
	b := NewProcessBackend()
	ctx := context.Background()

	spec := &Spec{
		ID:      "exec-3",
		Command: "sleep",
		Args:    []string{"10"},
		Timeout: 100 * time.Millisecond,
	}

	result, err := b.Execute(ctx, spec)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Status != ToolCallStatusFailed {
		t.Errorf("status = %v, want %v", result.Status, ToolCallStatusFailed)
	}
	if result.Error == "" {
		t.Error("expected error message for timeout")
	}
}

func TestProcessBackendCancel(t *testing.T) {
	b := NewProcessBackend()
	ctx := context.Background()

	spec := &Spec{
		ID:      "exec-4",
		Command: "sleep",
		Args:    []string{"10"},
		Timeout: 30 * time.Second,
	}

	// Start execution in goroutine
	go func() {
		_, _ = b.Execute(ctx, spec)
	}()

	// Give it time to start running
	time.Sleep(100 * time.Millisecond)

	if !b.IsRunning("exec-4") {
		t.Error("expected execution to be running")
	}

	if err := b.Cancel("exec-4"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	// Wait a bit for cancellation to propagate
	time.Sleep(200 * time.Millisecond)

	if b.IsRunning("exec-4") {
		t.Error("expected execution to no longer be running after cancel")
	}
}

func TestProcessBackendCancelNotFound(t *testing.T) {
	b := NewProcessBackend()
	if err := b.Cancel("nonexistent-id"); err != ErrNotFound {
		t.Errorf("cancel nonexistent: err = %v, want ErrNotFound", err)
	}
}

func TestProcessBackendSecurityLevel(t *testing.T) {
	b := NewProcessBackend()
	if b.SecurityLevel() != SecurityLevelProcess {
		t.Errorf("security level = %v, want %v", b.SecurityLevel(), SecurityLevelProcess)
	}
	if b.ID() != "process" {
		t.Errorf("id = %q, want %q", b.ID(), "process")
	}
}

func TestContainerBackendNotImplemented(t *testing.T) {
	b := NewContainerBackend(ContainerConfig{Runtime: "docker", Image: "ubuntu"})
	if b.SecurityLevel() != SecurityLevelContainer {
		t.Errorf("security level = %v, want %v", b.SecurityLevel(), SecurityLevelContainer)
	}
	if b.ID() != "container" {
		t.Errorf("id = %q, want %q", b.ID(), "container")
	}
	_, err := b.Execute(context.Background(), &Spec{ID: "x"})
	if !errors.Is(err, ErrNotImplemented) {
		t.Errorf("execute: err = %v, want ErrNotImplemented", err)
	}
	if err := b.Cancel("x"); !errors.Is(err, ErrNotImplemented) {
		t.Errorf("cancel: err = %v, want ErrNotImplemented", err)
	}
	if b.IsRunning("x") {
		t.Error("IsRunning should return false for unimplemented backend")
	}
}

func TestVMBackendNotImplemented(t *testing.T) {
	b := NewVMBackend(VMConfig{Hypervisor: "kvm", Image: "ubuntu", MemoryMB: 2048, CPUs: 2})
	if b.SecurityLevel() != SecurityLevelVM {
		t.Errorf("security level = %v, want %v", b.SecurityLevel(), SecurityLevelVM)
	}
	if b.ID() != "vm" {
		t.Errorf("id = %q, want %q", b.ID(), "vm")
	}
	_, err := b.Execute(context.Background(), &Spec{ID: "x"})
	if !errors.Is(err, ErrNotImplemented) {
		t.Errorf("execute: err = %v, want ErrNotImplemented", err)
	}
}

func TestValidateWorkDir(t *testing.T) {
	if err := ValidateWorkDir(""); err == nil {
		t.Error("expected error for empty workdir")
	}
	if err := ValidateWorkDir("relative/path"); err == nil {
		t.Error("expected error for relative workdir")
	}
	if err := ValidateWorkDir("/tmp"); err != nil {
		t.Errorf("expected no error for /tmp, got %v", err)
	}
}

func TestNewResult(t *testing.T) {
	r := NewResult("res-1", "process")
	if r.ID != "res-1" {
		t.Errorf("id = %q, want %q", r.ID, "res-1")
	}
	if r.Status != ToolCallStatusPending {
		t.Errorf("status = %v, want %v", r.Status, ToolCallStatusPending)
	}
	if r.Backend != "process" {
		t.Errorf("backend = %q, want %q", r.Backend, "process")
	}
	if r.StartedAt == nil {
		t.Error("started_at should be set")
	}
}

func TestTerminalStatuses(t *testing.T) {
	if !ToolCallStatusCompleted.IsTerminal() {
		t.Error("completed should be terminal")
	}
	if !ToolCallStatusFailed.IsTerminal() {
		t.Error("failed should be terminal")
	}
	if !ToolCallStatusCancelled.IsTerminal() {
		t.Error("cancelled should be terminal")
	}
	if ToolCallStatusPending.IsTerminal() {
		t.Error("pending should not be terminal")
	}
	if ToolCallStatusRunning.IsTerminal() {
		t.Error("running should not be terminal")
	}
}

func TestSandboxDir(t *testing.T) {
	dir := t.TempDir()
	_ = dir
	// Ensure sandbox directory creation works
	if err := os.MkdirAll(filepath.Join(dir, "sandbox"), 0o755); err != nil {
		t.Fatalf("mkdir sandbox dir: %v", err)
	}
}

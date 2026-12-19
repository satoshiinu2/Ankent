package tool

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/satoshiinu/ankent/internal/runtime"
)

func newTestRegistry(t *testing.T) (*Registry, *runtime.Store) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Logf("store close: %v", err)
		}
	})
	return NewRegistry(store), store
}

func TestRegistryRegisterValidTool(t *testing.T) {
	reg, _ := newTestRegistry(t)
	tool := runtime.NewTool("t1", "file_read", "Read a file",
		`{"type":"object"}`, `{"type":"object"}`,
		[]string{runtime.PermFileRead}, false, false)
	if err := reg.Register(tool); err != nil {
		t.Fatalf("register: %v", err)
	}
	got := reg.Get("file_read")
	if got == nil {
		t.Fatal("expected to get registered tool")
	}
	if got.ID != "t1" {
		t.Errorf("id = %q, want %q", got.ID, "t1")
	}
}

func TestRegistryRegisterInvalidTool(t *testing.T) {
	reg, _ := newTestRegistry(t)

	// Nil tool.
	if err := reg.Register(nil); err == nil {
		t.Error("expected error for nil tool")
	} else if !errors.Is(err, ErrInvalidTool) {
		t.Errorf("expected ErrInvalidTool, got %v", err)
	}

	// Empty ID.
	tool := runtime.NewTool("", "no_id", "desc", `{}`, `{}`, nil, false, false)
	if err := reg.Register(tool); err == nil {
		t.Error("expected error for empty ID")
	} else if !errors.Is(err, ErrInvalidTool) {
		t.Errorf("expected ErrInvalidTool, got %v", err)
	}

	// Empty name.
	tool = runtime.NewTool("t2", "", "desc", `{}`, `{}`, nil, false, false)
	if err := reg.Register(tool); err == nil {
		t.Error("expected error for empty name")
	} else if !errors.Is(err, ErrInvalidTool) {
		t.Errorf("expected ErrInvalidTool, got %v", err)
	}

	// Empty description.
	tool = runtime.NewTool("t3", "no_desc", "", `{}`, `{}`, nil, false, false)
	if err := reg.Register(tool); err == nil {
		t.Error("expected error for empty description")
	} else if !errors.Is(err, ErrInvalidTool) {
		t.Errorf("expected ErrInvalidTool, got %v", err)
	}

	// Invalid input_schema JSON.
	tool = runtime.NewTool("t4", "bad_schema", "desc", `not-json`, `{}`, nil, false, false)
	if err := reg.Register(tool); err == nil {
		t.Error("expected error for invalid input_schema")
	} else if !errors.Is(err, ErrInvalidTool) {
		t.Errorf("expected ErrInvalidTool, got %v", err)
	}
}

func TestRegistryRegisterDuplicate(t *testing.T) {
	reg, _ := newTestRegistry(t)
	tool1 := runtime.NewTool("t1", "file_read", "Read a file", `{}`, `{}`, nil, false, false)
	tool2 := runtime.NewTool("t2", "file_read", "Another read tool", `{}`, `{}`, nil, false, false)
	if err := reg.Register(tool1); err != nil {
		t.Fatalf("register first: %v", err)
	}
	if err := reg.Register(tool2); err == nil {
		t.Error("expected error for duplicate tool name")
	} else if !errors.Is(err, ErrDuplicateTool) {
		t.Errorf("expected ErrDuplicateTool, got %v", err)
	}
}

func TestRegistryGetByID(t *testing.T) {
	reg, _ := newTestRegistry(t)
	tool := runtime.NewTool("t1", "file_read", "Read a file", `{}`, `{}`, nil, false, false)
	if err := reg.Register(tool); err != nil {
		t.Fatalf("register: %v", err)
	}
	got := reg.GetByID("t1")
	if got == nil {
		t.Fatal("expected to get tool by ID")
	}
	if got.Name != "file_read" {
		t.Errorf("name = %q, want %q", got.Name, "file_read")
	}
	if reg.GetByID("nonexistent") != nil {
		t.Error("expected nil for nonexistent ID")
	}
}

func TestRegistryList(t *testing.T) {
	reg, _ := newTestRegistry(t)
	for i := 0; i < 3; i++ {
		tool := runtime.NewTool(runtime.NextID(), "tool_"+string(rune('a'+i)), "desc", `{}`, `{}`, nil, false, false)
		if err := reg.Register(tool); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	tools := reg.List()
	if len(tools) != 3 {
		t.Errorf("list count = %d, want 3", len(tools))
	}
}

func TestRegistryLLMDefinition(t *testing.T) {
	reg, _ := newTestRegistry(t)
	tool := runtime.NewTool("t1", "file_read", "Read a file",
		`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`,
		`{"type":"object","properties":{"content":{"type":"string"}}}`,
		[]string{runtime.PermFileRead}, false, false)
	if err := reg.Register(tool); err != nil {
		t.Fatalf("register: %v", err)
	}

	def := LLMDefinition(tool)
	if def["name"] != "file_read" {
		t.Errorf("name = %v, want file_read", def["name"])
	}
	if def["description"] != "Read a file" {
		t.Errorf("description = %v, want Read a file", def["description"])
	}
	params, ok := def["parameters"].(map[string]interface{})
	if !ok {
		t.Fatal("parameters not a map")
	}
	if params["type"] != "object" {
		t.Errorf("parameters type = %v, want object", params["type"])
	}

	defs := reg.LLMDefinitions()
	if len(defs) != 1 {
		t.Errorf("definitions count = %d, want 1", len(defs))
	}
}

func TestRegistryCheckPermission(t *testing.T) {
	reg, _ := newTestRegistry(t)
	normal := runtime.NewTool("t1", "file_read", "Read", `{}`, `{}`, []string{runtime.PermFileRead}, false, false)
	destructive := runtime.NewTool("t2", "file_delete", "Delete", `{}`, `{}`, nil, false, true)

	// Project zone: normal allowed, destructive needs approval.
	allowed, approval, err := reg.CheckPermission(normal, ZoneProject)
	if err != nil {
		t.Fatalf("check permission: %v", err)
	}
	if !allowed || approval {
		t.Errorf("normal tool in project zone: allowed=%v approval=%v, want true false", allowed, approval)
	}

	allowed, approval, err = reg.CheckPermission(destructive, ZoneProject)
	if err != nil {
		t.Fatalf("check permission: %v", err)
	}
	if allowed || !approval {
		t.Errorf("destructive tool in project zone: allowed=%v approval=%v, want false true", allowed, approval)
	}

	// Project external zone: always needs approval.
	allowed, approval, err = reg.CheckPermission(normal, ZoneProjectExternal)
	if err != nil {
		t.Fatalf("check permission: %v", err)
	}
	if allowed || !approval {
		t.Errorf("normal tool in external zone: allowed=%v approval=%v, want false true", allowed, approval)
	}

	// Unknown zone: error.
	_, _, err = reg.CheckPermission(normal, "unknown_zone")
	if err == nil {
		t.Error("expected error for unknown zone")
	}
}

func TestRegistryClassifyZone(t *testing.T) {
	if got := ClassifyZone("/home/user/project/file.txt", "/home/user/project"); got != ZoneProject {
		t.Errorf("classify project path = %q, want %q", got, ZoneProject)
	}
	if got := ClassifyZone("/etc/hosts", "/home/user/project"); got != ZoneProjectExternal {
		t.Errorf("classify external path = %q, want %q", got, ZoneProjectExternal)
	}
}

func TestRegistryLoadFromStore(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := runtime.NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	tool := runtime.NewTool("t1", "file_read", "Read a file", `{}`, `{}`, nil, false, false)
	if err := store.InsertTool(tool); err != nil {
		t.Fatalf("insert tool: %v", err)
	}

	reg := NewRegistry(store)
	if err := reg.LoadFromStore(); err != nil {
		t.Fatalf("load from store: %v", err)
	}
	got := reg.Get("file_read")
	if got == nil {
		t.Fatal("expected to load tool from store")
	}
	if got.ID != "t1" {
		t.Errorf("id = %q, want %q", got.ID, "t1")
	}
}

package memory

import (
	"os"
	"testing"
)

func TestMemoryWriteReadDelete(t *testing.T) {
	dir := t.TempDir()
	m, err := NewMemory(dir)
	if err != nil {
		t.Fatalf("new memory: %v", err)
	}

	// Write a record.
	rec, err := m.Write("note-a", []byte("hello memory"))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if rec.ID != "note-a" {
		t.Errorf("id = %q, want %q", rec.ID, "note-a")
	}
	if rec.Version != 1 {
		t.Errorf("version = %d, want %d", rec.Version, 1)
	}
	if string(rec.Content) != "hello memory" {
		t.Errorf("content = %q, want %q", string(rec.Content), "hello memory")
	}

	// Read it back.
	got, err := m.Read("note-a")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got.Version != 1 || string(got.Content) != "hello memory" {
		t.Errorf("read = {version:%d content:%q}, want {version:1 content:%q}", got.Version, string(got.Content), "hello memory")
	}

	// Bump the version with a second write.
	rec2, err := m.Write("note-a", []byte("updated"))
	if err != nil {
		t.Fatalf("second write: %v", err)
	}
	if rec2.Version != 2 {
		t.Errorf("second version = %d, want %d", rec2.Version, 2)
	}
	got2, err := m.Read("note-a")
	if err != nil {
		t.Fatalf("read after second write: %v", err)
	}
	if got2.Version != 2 || string(got2.Content) != "updated" {
		t.Errorf("read after second = {version:%d content:%q}, want {version:2 content:%q}", got2.Version, string(got2.Content), "updated")
	}

	// Delete it.
	if err := m.Delete("note-a"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := m.Read("note-a"); err != ErrNotFound {
		t.Errorf("read after delete: err = %v, want ErrNotFound", err)
	}
	// Deleting again returns ErrNotFound.
	if err := m.Delete("note-a"); err != ErrNotFound {
		t.Errorf("delete again: err = %v, want ErrNotFound", err)
	}
}

func TestMemoryReadMissing(t *testing.T) {
	dir := t.TempDir()
	m, err := NewMemory(dir)
	if err != nil {
		t.Fatalf("new memory: %v", err)
	}
	if _, err := m.Read("does-not-exist"); err != ErrNotFound {
		t.Errorf("read missing: err = %v, want ErrNotFound", err)
	}
}

func TestMemoryListSorted(t *testing.T) {
	dir := t.TempDir()
	m, err := NewMemory(dir)
	if err != nil {
		t.Fatalf("new memory: %v", err)
	}
	// Insert out of order.
	for _, id := range []string{"gamma", "alpha", "beta"} {
		if _, err := m.Write(id, []byte(id)); err != nil {
			t.Fatalf("write %s: %v", id, err)
		}
	}
	ids, err := m.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	want := []string{"alpha", "beta", "gamma"}
	for i, id := range ids {
		if id != want[i] {
			t.Errorf("ids[%d] = %q, want %q", i, id, want[i])
		}
	}
}

func TestMemoryAtomicWriteLeavesNoTemp(t *testing.T) {
	dir := t.TempDir()
	m, err := NewMemory(dir)
	if err != nil {
		t.Fatalf("new memory: %v", err)
	}
	if _, err := m.Write("x", []byte("data")); err != nil {
		t.Fatalf("write: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
	}
	if names["x.md.tmp"] {
		t.Error("temp file left behind after write")
	}
	if !names["x.md"] || !names["x.md.version"] {
		t.Errorf("expected x.md and x.md.version, got %v", names)
	}
}

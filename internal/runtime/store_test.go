package runtime

import (
	"path/filepath"
	"testing"
	"time"
)

func tempStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Logf("store close: %v", err)
		}
	})
	return store, dbPath
}

func TestStoreInsertAndGet(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatalf("insert: %v", err)
	}

	got, err := store.Get("t1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != "t1" {
		t.Errorf("id = %q, want %q", got.ID, "t1")
	}
	if got.Type != "echo" {
		t.Errorf("type = %q, want %q", got.Type, "echo")
	}
	if got.Status != TaskStatusPending {
		t.Errorf("status = %q, want %q", got.Status, TaskStatusPending)
	}
	if string(got.Payload) != "hello" {
		t.Errorf("payload = %q, want %q", string(got.Payload), "hello")
	}
	if got.CreatedAt.IsZero() {
		t.Error("created_at should not be zero")
	}
}

func TestStoreGetNotFound(t *testing.T) {
	store, _ := tempStore(t)
	if _, err := store.Get("missing"); err != ErrTaskNotFound {
		t.Errorf("expected ErrTaskNotFound, got %v", err)
	}
}

func TestStoreUpdateAndTransition(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	got.Result = []byte("world")
	if err := got.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := got.Transition(TaskStatusCompleted); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(got); err != nil {
		t.Fatalf("update: %v", err)
	}

	again, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != TaskStatusCompleted {
		t.Errorf("status = %q, want %q", again.Status, TaskStatusCompleted)
	}
	if string(again.Result) != "world" {
		t.Errorf("result = %q, want %q", string(again.Result), "world")
	}
}

func TestStoreUpdateRegressesTransition(t *testing.T) {
	store, _ := tempStore(t)
	task := NewTask("t1", "echo", []byte("hello"))
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Get("t1")
	if err := got.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := got.Transition(TaskStatusCompleted); err != nil {
		t.Fatal(err)
	}
	// try to go back to pending - rejected by Task.Transition
	if err := got.Transition(TaskStatusPending); err == nil {
		t.Fatal("expected error for completed->pending")
	}
	// persisting the completed state is fine
	if err := store.Update(got); err != nil {
		t.Fatalf("update completed task: %v", err)
	}
}

func TestStoreListPending(t *testing.T) {
	store, _ := tempStore(t)
	for i := 0; i < 3; i++ {
		tt := NewTask(nilTaskID(i), "echo", []byte("x"))
		if err := store.Insert(tt); err != nil {
			t.Fatal(err)
		}
	}
	// mark one completed
	done, _ := store.Get(nilTaskID(0))
	if err := done.Transition(TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	done.Transition(TaskStatusCompleted)
	if err := store.Update(done); err != nil {
		t.Fatal(err)
	}

	pending, err := store.List(TaskStatusPending)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 2 {
		t.Errorf("pending count = %d, want 2", len(pending))
	}
	all, err := store.List("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("all count = %d, want 3", len(all))
	}
}

func nilTaskID(i int) string {
	return string(rune('a' + i))
}

func TestStoreRoundTripTimestamps(t *testing.T) {
	store, _ := tempStore(t)
	now := time.Now()
	task := NewTask("t1", "echo", []byte("hello"))
	task.CreatedAt = now
	task.UpdatedAt = now
	if err := store.Insert(task); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.CreatedAt.Equal(now) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, now)
	}
	if !got.UpdatedAt.Equal(now) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, now)
	}
}

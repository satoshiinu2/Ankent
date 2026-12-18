// Package memory provides a file-based knowledge store for Ankent.
//
// Records are Markdown files stored on disk. Writes are atomic (temp file +
// rename) and each file is guarded by its own RWMutex so concurrent readers can
// coexist while writers serialize per file. Every write bumps a per-file
// version, giving change history and rollback points.
package memory

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
)

// ErrNotFound is returned when a record does not exist.
var ErrNotFound = errors.New("record not found")

// Record is a single Markdown knowledge/experience entry with a version.
type Record struct {
	ID      string
	Content []byte
	Version int
}

// Memory is a file-based store of versioned Markdown records.
type Memory struct {
	dir   string
	log   *slog.Logger
	mu    sync.Mutex               // guards locks map
	locks map[string]*sync.RWMutex // per-file locks
}

// NewMemory opens (or creates) the memory directory at dir and returns a Store.
func NewMemory(dir string) (*Memory, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Memory{
		dir:   dir,
		log:   slog.Default(),
		locks: make(map[string]*sync.RWMutex),
	}, nil
}

// fileLock returns the RWMutex for the given record id, creating it if needed.
func (m *Memory) fileLock(id string) *sync.RWMutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	lk, ok := m.locks[id]
	if !ok {
		lk = &sync.RWMutex{}
		m.locks[id] = lk
	}
	return lk
}

// recordPath returns the on-disk path for a record id.
func (m *Memory) recordPath(id string) string {
	return filepath.Join(m.dir, id+".md")
}

// Read loads the record with the given id, returning ErrNotFound when absent.
func (m *Memory) Read(id string) (*Record, error) {
	lk := m.fileLock(id)
	lk.RLock()
	defer lk.RUnlock()

	path := m.recordPath(id)
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &Record{ID: id, Content: content, Version: m.version(path)}, nil
}

// version returns the version stored in the record's sidecar, or 0 if absent.
func (m *Memory) version(path string) int {
	data, err := os.ReadFile(path + ".version")
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(string(data))
	if err != nil {
		return 0
	}
	return n
}

// Write atomically writes content to the record with the given id, bumping its
// version. Creates the record if it does not exist.
func (m *Memory) Write(id string, content []byte) (*Record, error) {
	lk := m.fileLock(id)
	lk.Lock()
	defer lk.Unlock()

	path := m.recordPath(id)
	next := m.version(path) + 1

	// Atomic write: temp file in the same directory, then rename.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	// Persist the new version sidecar.
	if err := os.WriteFile(path+".version", []byte(strconv.Itoa(next)), 0o644); err != nil {
		return nil, err
	}
	return &Record{ID: id, Content: content, Version: next}, nil
}

// Delete removes the record with the given id, returning ErrNotFound when absent.
func (m *Memory) Delete(id string) error {
	lk := m.fileLock(id)
	lk.Lock()
	defer lk.Unlock()

	path := m.recordPath(id)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	os.Remove(path + ".version") // ignore error: sidecar may be absent
	return nil
}

// List returns all record ids in sorted order.
func (m *Memory) List() ([]string, error) {
	m.mu.Lock()
	entries, err := os.ReadDir(m.dir)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() || !hasSuffix(e.Name(), ".md") {
			continue
		}
		ids = append(ids, e.Name()[:len(e.Name())-3])
	}
	sort.Strings(ids)
	return ids, nil
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

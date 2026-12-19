// Package session manages conversation sessions and context building.
//
// A session holds a conversation's messages, summary, and metadata. The session
// manager builds the context window for the cognitive core: recent turns (raw),
// past summaries, relevant long-term memory, identity, and current goals.
package session

import (
	"fmt"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// ContextWindow holds the assembled context for a single turn.
type ContextWindow struct {
	SessionID   string
	Identity    string               // rendered identity text
	Goals       []string             // active goal descriptions
	RecentTurns []*runtime.Message   // last N turns (raw)
	Summary     string               // session summary (long-term memory)
	LongTerm    []string             // relevant long-term memory excerpts
	MaxTokens   int                  // token budget for context
	MaxTurns    int                  // max raw turns to include
}

// Manager creates, resumes, and manages sessions.
type Manager struct {
	store *runtime.Store
}

// NewManager creates a session manager.
func NewManager(store *runtime.Store) *Manager {
	return &Manager{store: store}
}

// Create creates a new session with an optional title.
func (m *Manager) Create(id, title string) (*runtime.Session, error) {
	sess := runtime.NewSession(id, title)
	if err := m.store.InsertSession(sess); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return sess, nil
}

// Get loads a session by ID.
func (m *Manager) Get(id string) (*runtime.Session, error) {
	sess, err := m.store.GetSession(id)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	return sess, nil
}

// List returns all sessions ordered by last activity.
func (m *Manager) List() ([]*runtime.Session, error) {
	sessions, err := m.store.ListSessions()
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	return sessions, nil
}

// UpdateLastActive updates the session's last_active_at timestamp.
func (m *Manager) UpdateLastActive(id string) error {
	sess, err := m.store.GetSession(id)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	sess.LastActiveAt = time.Now()
	if err := m.store.UpdateSession(sess); err != nil {
		return fmt.Errorf("update session: %w", err)
	}
	return nil
}

// SetTitle changes the session title.
func (m *Manager) SetTitle(id, title string) error {
	sess, err := m.store.GetSession(id)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	sess.Title = title
	if err := m.store.UpdateSession(sess); err != nil {
		return fmt.Errorf("update session title: %w", err)
	}
	return nil
}

// AddMessage appends a message to a session and updates last_active_at.
func (m *Manager) AddMessage(sessionID, role, content, metadata string) error {
	msg := runtime.NewMessage(runtime.NextID(), sessionID, role, content)
	msg.Metadata = metadata
	if err := m.store.InsertMessage(msg); err != nil {
		return fmt.Errorf("insert message: %w", err)
	}
	if err := m.UpdateLastActive(sessionID); err != nil {
		return fmt.Errorf("update last active: %w", err)
	}
	return nil
}

// RecentMessages returns the last n messages for a session.
func (m *Manager) RecentMessages(sessionID string, n int) ([]*runtime.Message, error) {
	if n <= 0 {
		return nil, nil
	}
	return m.store.ListMessages(sessionID, n)
}

// BuildContext assembles a ContextWindow for the cognitive core.
//
// Context composition (priority order):
//   1. Identity (from identity.md)
//   2. Current goals (from goals table)
//   3. Recent turns (raw, up to MaxTurns)
//   4. Session summary (long-term memory)
//   5. Relevant long-term memory excerpts
func (m *Manager) BuildContext(sessionID string, identityText string, maxTurns, maxTokens int) (*ContextWindow, error) {
	sess, err := m.store.GetSession(sessionID)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	goals, err := m.store.ListActiveGoals()
	if err != nil {
		return nil, fmt.Errorf("list goals: %w", err)
	}
	goalDescs := make([]string, 0, len(goals))
	for _, g := range goals {
		goalDescs = append(goalDescs, g.Description)
	}

	recent, err := m.store.ListMessages(sessionID, maxTurns)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}

	return &ContextWindow{
		SessionID:   sessionID,
		Identity:    identityText,
		Goals:       goalDescs,
		RecentTurns: recent,
		Summary:     sess.Summary,
		MaxTokens:   maxTokens,
		MaxTurns:    maxTurns,
	}, nil
}

// SetSummary updates the session summary.
func (m *Manager) SetSummary(sessionID, summary string) error {
	sess, err := m.store.GetSession(sessionID)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	sess.Summary = summary
	if err := m.store.UpdateSession(sess); err != nil {
		return fmt.Errorf("update session summary: %w", err)
	}
	return nil
}

// Archive marks a session as archived.
func (m *Manager) Archive(id string) error {
	sess, err := m.store.GetSession(id)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}
	sess.Status = "archived"
	if err := m.store.UpdateSession(sess); err != nil {
		return fmt.Errorf("archive session: %w", err)
	}
	return nil
}

// NewID is an alias for runtime.NextID.
func NewID() string {
	return runtime.NextID()
}

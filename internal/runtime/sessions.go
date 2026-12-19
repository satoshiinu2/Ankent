package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// Session represents a conversation session.
type Session struct {
	ID           string
	Title        string
	CreatedAt    time.Time
	LastActiveAt time.Time
	Summary      string
	Status       string
}

// NewSession creates a new active session.
func NewSession(id, title string) *Session {
	now := time.Now()
	return &Session{
		ID:           id,
		Title:        title,
		CreatedAt:    now,
		LastActiveAt: now,
		Status:       "active",
	}
}

// InsertSession persists a new session.
func (s *Store) InsertSession(sess *Session) error {
	const q = `INSERT INTO sessions (id, title, created_at, last_active_at, summary, status)
	           VALUES (?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, sess.ID, sess.Title, sess.CreatedAt.Format(time.RFC3339Nano),
		sess.LastActiveAt.Format(time.RFC3339Nano), sess.Summary, sess.Status)
	if err != nil {
		return fmt.Errorf("insert session %s: %w", sess.ID, err)
	}
	return nil
}

// GetSession loads a session by ID.
func (s *Store) GetSession(id string) (*Session, error) {
	const q = `SELECT id, title, created_at, last_active_at, summary, status
	           FROM sessions WHERE id = ?`
	sess := &Session{}
	var createdAt, lastActiveAt string
	if err := s.db.QueryRow(q, id).Scan(&sess.ID, &sess.Title, &createdAt, &lastActiveAt,
		&sess.Summary, &sess.Status); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query session %s: %w", id, err)
	}
	var err error
	sess.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for session %s: %w", id, err)
	}
	sess.LastActiveAt, err = time.Parse(time.RFC3339Nano, lastActiveAt)
	if err != nil {
		return nil, fmt.Errorf("parse last_active_at for session %s: %w", id, err)
	}
	return sess, nil
}

// UpdateSession persists changes to an existing session.
func (s *Store) UpdateSession(sess *Session) error {
	const q = `UPDATE sessions SET title = ?, last_active_at = ?, summary = ?, status = ?
	           WHERE id = ?`
	_, err := s.db.Exec(q, sess.Title, sess.LastActiveAt.Format(time.RFC3339Nano),
		sess.Summary, sess.Status, sess.ID)
	if err != nil {
		return fmt.Errorf("update session %s: %w", sess.ID, err)
	}
	return nil
}

// ListSessions returns all sessions ordered by last_active_at descending.
func (s *Store) ListSessions() ([]*Session, error) {
	rows, err := s.db.Query(`SELECT id, title, created_at, last_active_at, summary, status
	                         FROM sessions ORDER BY last_active_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query sessions: %w", err)
	}
	defer rows.Close()

	var sessions []*Session
	for rows.Next() {
		sess := &Session{}
		var createdAt, lastActiveAt string
		if err := rows.Scan(&sess.ID, &sess.Title, &createdAt, &lastActiveAt,
			&sess.Summary, &sess.Status); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		var parseErr error
		sess.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		sess.LastActiveAt, parseErr = time.Parse(time.RFC3339Nano, lastActiveAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse last_active_at: %w", parseErr)
		}
		sessions = append(sessions, sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}
	return sessions, nil
}

// DeleteSession removes a session by ID.
func (s *Store) DeleteSession(id string) error {
	const q = `DELETE FROM sessions WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete session %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

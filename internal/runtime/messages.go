package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// Message represents a single message in a conversation.
type Message struct {
	ID        string
	SessionID string
	Role      string // "user", "assistant", "system", "thought"
	Content   string
	Timestamp time.Time
	Metadata  string // JSON metadata
}

// NewMessage creates a new message.
func NewMessage(id, sessionID, role, content string) *Message {
	return &Message{
		ID:        id,
		SessionID: sessionID,
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
	}
}

// InsertMessage persists a new message.
func (s *Store) InsertMessage(msg *Message) error {
	const q = `INSERT INTO messages (id, session_id, role, content, timestamp, metadata)
	           VALUES (?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, msg.ID, msg.SessionID, msg.Role, msg.Content,
		msg.Timestamp.Format(time.RFC3339Nano), msg.Metadata)
	if err != nil {
		return fmt.Errorf("insert message %s: %w", msg.ID, err)
	}
	return nil
}

// GetMessage loads a message by ID.
func (s *Store) GetMessage(id string) (*Message, error) {
	const q = `SELECT id, session_id, role, content, timestamp, metadata
	           FROM messages WHERE id = ?`
	msg := &Message{}
	var timestamp string
	if err := s.db.QueryRow(q, id).Scan(&msg.ID, &msg.SessionID, &msg.Role, &msg.Content,
		&timestamp, &msg.Metadata); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query message %s: %w", id, err)
	}
	var err error
	msg.Timestamp, err = time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return nil, fmt.Errorf("parse timestamp for message %s: %w", id, err)
	}
	return msg, nil
}

// ListMessages returns messages for a session ordered by timestamp ascending.
func (s *Store) ListMessages(sessionID string, limit int) ([]*Message, error) {
	var rows *sql.Rows
	var err error
	if limit > 0 {
		rows, err = s.db.Query(`SELECT id, session_id, role, content, timestamp, metadata
		                        FROM messages WHERE session_id = ? ORDER BY timestamp ASC LIMIT ?`,
			sessionID, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, session_id, role, content, timestamp, metadata
		                        FROM messages WHERE session_id = ? ORDER BY timestamp ASC`,
			sessionID)
	}
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var messages []*Message
	for rows.Next() {
		msg := &Message{}
		var timestamp string
		if err := rows.Scan(&msg.ID, &msg.SessionID, &msg.Role, &msg.Content,
			&timestamp, &msg.Metadata); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		var parseErr error
		msg.Timestamp, parseErr = time.Parse(time.RFC3339Nano, timestamp)
		if parseErr != nil {
			return nil, fmt.Errorf("parse timestamp: %w", parseErr)
		}
		messages = append(messages, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}
	return messages, nil
}

// DeleteMessage removes a message by ID.
func (s *Store) DeleteMessage(id string) error {
	const q = `DELETE FROM messages WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete message %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

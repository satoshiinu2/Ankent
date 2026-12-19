package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// Experience represents a recorded experience or evaluation result.
type Experience struct {
	ID                 string
	Type               string // "reflection", "task_result", "conversation", "learning"
	Summary            string
	Rationale          string
	Result             string
	Learning           string
	IdentityConsistency float64 // 0.0-1.0
	UsefulnessScore    float64 // 0.0-1.0
	CreatedAt          time.Time
	RelatedSessionID   string
	RelatedMessageID   string
	RelatedGoalID      string
}

// NewExperience creates a new experience record.
func NewExperience(id, typ, summary string) *Experience {
	return &Experience{
		ID:        id,
		Type:      typ,
		Summary:   summary,
		CreatedAt: time.Now(),
	}
}

// InsertExperience persists a new experience.
func (s *Store) InsertExperience(exp *Experience) error {
	const q = `INSERT INTO experiences (id, type, summary, rationale, result, learning,
	           identity_consistency, usefulness_score, created_at, related_session_id,
	           related_message_id, related_goal_id)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, exp.ID, exp.Type, exp.Summary, exp.Rationale, exp.Result,
		exp.Learning, exp.IdentityConsistency, exp.UsefulnessScore, exp.CreatedAt.Format(time.RFC3339Nano),
		exp.RelatedSessionID, exp.RelatedMessageID, exp.RelatedGoalID)
	if err != nil {
		return fmt.Errorf("insert experience %s: %w", exp.ID, err)
	}
	return nil
}

// GetExperience loads an experience by ID.
func (s *Store) GetExperience(id string) (*Experience, error) {
	const q = `SELECT id, type, summary, rationale, result, learning, identity_consistency,
	           usefulness_score, created_at, related_session_id, related_message_id, related_goal_id
	           FROM experiences WHERE id = ?`
	exp := &Experience{}
	var createdAt string
	if err := s.db.QueryRow(q, id).Scan(&exp.ID, &exp.Type, &exp.Summary, &exp.Rationale,
		&exp.Result, &exp.Learning, &exp.IdentityConsistency, &exp.UsefulnessScore,
		&createdAt, &exp.RelatedSessionID, &exp.RelatedMessageID, &exp.RelatedGoalID); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query experience %s: %w", id, err)
	}
	var err error
	exp.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for experience %s: %w", id, err)
	}
	return exp, nil
}

// ListExperiences returns experiences ordered by created_at descending, with optional limit.
func (s *Store) ListExperiences(limit int) ([]*Experience, error) {
	var rows *sql.Rows
	var err error
	if limit > 0 {
		rows, err = s.db.Query(`SELECT id, type, summary, rationale, result, learning,
		                        identity_consistency, usefulness_score, created_at,
		                        related_session_id, related_message_id, related_goal_id
		                        FROM experiences ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, type, summary, rationale, result, learning,
		                        identity_consistency, usefulness_score, created_at,
		                        related_session_id, related_message_id, related_goal_id
		                        FROM experiences ORDER BY created_at DESC`)
	}
	if err != nil {
		return nil, fmt.Errorf("query experiences: %w", err)
	}
	defer rows.Close()

	var experiences []*Experience
	for rows.Next() {
		exp := &Experience{}
		var createdAt string
		if err := rows.Scan(&exp.ID, &exp.Type, &exp.Summary, &exp.Rationale, &exp.Result,
			&exp.Learning, &exp.IdentityConsistency, &exp.UsefulnessScore, &createdAt,
			&exp.RelatedSessionID, &exp.RelatedMessageID, &exp.RelatedGoalID); err != nil {
			return nil, fmt.Errorf("scan experience: %w", err)
		}
		var parseErr error
		exp.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		experiences = append(experiences, exp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate experiences: %w", err)
	}
	return experiences, nil
}

// DeleteExperience removes an experience by ID.
func (s *Store) DeleteExperience(id string) error {
	const q = `DELETE FROM experiences WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete experience %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

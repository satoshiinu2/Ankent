package runtime

import (
	"database/sql"
	"fmt"
	"time"
)

// IdentityChangeLog represents a recorded change to the identity.
type IdentityChangeLog struct {
	ID              string
	Section         string // "core", "values", "interests", "principles", "self_awareness"
	OldValue        string
	NewValue        string
	Reason          string
	ChangedBy       string // "system", "self_proposal", "user"
	ApprovalStatus  string // "pending", "approved", "rejected"
	CreatedAt       time.Time
	ApprovedAt      *time.Time
}

// NewIdentityChangeLog creates a new identity change log entry.
func NewIdentityChangeLog(id, section, oldValue, newValue, reason, changedBy, approvalStatus string) *IdentityChangeLog {
	return &IdentityChangeLog{
		ID:            id,
		Section:       section,
		OldValue:      oldValue,
		NewValue:      newValue,
		Reason:        reason,
		ChangedBy:     changedBy,
		ApprovalStatus: approvalStatus,
		CreatedAt:     time.Now(),
	}
}

// InsertIdentityChangeLog persists a new identity change log entry.
func (s *Store) InsertIdentityChangeLog(log *IdentityChangeLog) error {
	const q = `INSERT INTO identity_change_log (id, section, old_value, new_value, reason,
	           changed_by, approval_status, created_at, approved_at)
	           VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	var approvedAt interface{}
	if log.ApprovedAt != nil {
		approvedAt = log.ApprovedAt.Format(time.RFC3339Nano)
	}
	_, err := s.db.Exec(q, log.ID, log.Section, log.OldValue, log.NewValue, log.Reason,
		log.ChangedBy, log.ApprovalStatus, log.CreatedAt.Format(time.RFC3339Nano), approvedAt)
	if err != nil {
		return fmt.Errorf("insert identity change log %s: %w", log.ID, err)
	}
	return nil
}

// GetIdentityChangeLog loads a change log entry by ID.
func (s *Store) GetIdentityChangeLog(id string) (*IdentityChangeLog, error) {
	const q = `SELECT id, section, old_value, new_value, reason, changed_by, approval_status,
	           created_at, approved_at FROM identity_change_log WHERE id = ?`
	log := &IdentityChangeLog{}
	var createdAt string
	var approvedAt sql.NullString
	if err := s.db.QueryRow(q, id).Scan(&log.ID, &log.Section, &log.OldValue, &log.NewValue,
		&log.Reason, &log.ChangedBy, &log.ApprovalStatus, &createdAt, &approvedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query identity change log %s: %w", id, err)
	}
	var err error
	log.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for identity change log %s: %w", id, err)
	}
	if approvedAt.Valid {
		t, perr := time.Parse(time.RFC3339Nano, approvedAt.String)
		if perr != nil {
			return nil, fmt.Errorf("parse approved_at for identity change log %s: %w", id, perr)
		}
		log.ApprovedAt = &t
	}
	return log, nil
}

// ListIdentityChangeLogs returns change logs ordered by created_at descending.
// If approvalStatus is non-empty, only logs with that status are returned.
func (s *Store) ListIdentityChangeLogs(approvalStatus string, limit int) ([]*IdentityChangeLog, error) {
	var rows *sql.Rows
	var err error
	if approvalStatus != "" && limit > 0 {
		rows, err = s.db.Query(`SELECT id, section, old_value, new_value, reason, changed_by,
		                        approval_status, created_at, approved_at
		                        FROM identity_change_log WHERE approval_status = ?
		                        ORDER BY created_at DESC LIMIT ?`, approvalStatus, limit)
	} else if approvalStatus != "" {
		rows, err = s.db.Query(`SELECT id, section, old_value, new_value, reason, changed_by,
		                        approval_status, created_at, approved_at
		                        FROM identity_change_log WHERE approval_status = ?
		                        ORDER BY created_at DESC`, approvalStatus)
	} else if limit > 0 {
		rows, err = s.db.Query(`SELECT id, section, old_value, new_value, reason, changed_by,
		                        approval_status, created_at, approved_at
		                        FROM identity_change_log ORDER BY created_at DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(`SELECT id, section, old_value, new_value, reason, changed_by,
		                        approval_status, created_at, approved_at
		                        FROM identity_change_log ORDER BY created_at DESC`)
	}
	if err != nil {
		return nil, fmt.Errorf("query identity change logs: %w", err)
	}
	defer rows.Close()

	var logs []*IdentityChangeLog
	for rows.Next() {
		log := &IdentityChangeLog{}
		var createdAt string
		var approvedAt sql.NullString
		if err := rows.Scan(&log.ID, &log.Section, &log.OldValue, &log.NewValue, &log.Reason,
			&log.ChangedBy, &log.ApprovalStatus, &createdAt, &approvedAt); err != nil {
			return nil, fmt.Errorf("scan identity change log: %w", err)
		}
		var parseErr error
		log.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, createdAt)
		if parseErr != nil {
			return nil, fmt.Errorf("parse created_at: %w", parseErr)
		}
		if approvedAt.Valid {
			t, perr := time.Parse(time.RFC3339Nano, approvedAt.String)
			if perr != nil {
				return nil, fmt.Errorf("parse approved_at: %w", perr)
			}
			log.ApprovedAt = &t
		}
		logs = append(logs, log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate identity change logs: %w", err)
	}
	return logs, nil
}

// UpdateIdentityChangeLogApproval updates the approval status of a change log entry.
func (s *Store) UpdateIdentityChangeLogApproval(id, status string) error {
	var approvedAt interface{}
	if status == "approved" || status == "rejected" {
		approvedAt = time.Now().Format(time.RFC3339Nano)
	}
	const q = `UPDATE identity_change_log SET approval_status = ?, approved_at = ? WHERE id = ?`
	res, err := s.db.Exec(q, status, approvedAt, id)
	if err != nil {
		return fmt.Errorf("update identity change log %s approval: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

// DeleteIdentityChangeLog removes a change log entry by ID.
func (s *Store) DeleteIdentityChangeLog(id string) error {
	const q = `DELETE FROM identity_change_log WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete identity change log %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	return nil
}

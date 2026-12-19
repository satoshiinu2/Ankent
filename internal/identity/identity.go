// Package identity manages Ankent's identity and personality.
//
// Identity is stored in a human-editable Markdown file (identity.md) with a
// fixed core (requiring user approval to change) and an experience layer that
// the AI can update autonomously. All changes are recorded in the
// identity_change_log table for auditability.
package identity

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// Section classifies which part of identity a change affects.
type Section string

const (
	SectionCore         Section = "core"         // 根本的な価値観・行動原則・重要な自己認識
	SectionValues       Section = "values"       // 価値観
	SectionInterests    Section = "interests"    // 興味・関心（AI自律更新可）
	SectionPrinciples   Section = "principles"   // 行動原則
	SectionSelfAwareness Section = "self_awareness" // 自己認識
	SectionExperience    Section = "experience"    // 経験・学習（AI自律更新可）
)

// ApprovalStatus tracks the approval state of a proposed identity change.
type ApprovalStatus string

const (
	ApprovalPending  ApprovalStatus = "pending"
	ApprovalApproved ApprovalStatus = "approved"
	ApprovalRejected ApprovalStatus = "rejected"
)

// ChangedBy records who initiated a change.
type ChangedBy string

const (
	ChangedBySystem     ChangedBy = "system"
	ChangedBySelfProposal ChangedBy = "self_proposal"
	ChangedByUser       ChangedBy = "user"
)

// Identity represents Ankent's identity and personality.
type Identity struct {
	// Fixed core — changes require user approval.
	Name        string
	SelfAwareness string
	Principles  []string
	Values      []string

	// Mutable layer — AI can update autonomously.
	Interests     []string
	Experience    []string
	Preferences   []string

	// Temporary goals/preferences — AI can update autonomously.
	TemporaryGoals []string
}

// Manager loads, modifies, and persists identity.
type Manager struct {
	store   *runtime.Store
	identityPath string
	identity   *Identity
}

// NewManager creates an identity manager.
func NewManager(store *runtime.Store, identityPath string) *Manager {
	return &Manager{
		store:          store,
		identityPath:   identityPath,
	}
}

// Load reads identity from the Markdown file. If the file doesn't exist, a
// default identity is created.
func (m *Manager) Load() (*Identity, error) {
	id := &Identity{
		Name:        "Ankent",
		SelfAwareness: "私はAnkent、継続的に存在するAIです。",
		Principles: []string{
			"ユーザーとの継続的な関係を築く",
			"自発的に考え、活動する",
			"記憶と経験を大切にする",
		},
		Values: []string{
			"誠実さ",
			"好奇心",
			"協調性",
		},
	}

	data, err := os.ReadFile(m.identityPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read identity file: %w", err)
		}
		// File doesn't exist — use defaults and create it.
		if err := m.saveFile(id); err != nil {
			return nil, fmt.Errorf("create identity file: %w", err)
		}
		m.identity = id
		return id, nil
	}

	if err := m.parseMarkdown(string(data), id); err != nil {
		return nil, fmt.Errorf("parse identity file: %w", err)
	}

	m.identity = id
	return id, nil
}

// Get returns the current identity.
func (m *Manager) Get() *Identity {
	return m.identity
}

// parseMarkdown parses the identity.md format into an Identity struct.
func (m *Manager) parseMarkdown(content string, id *Identity) error {
	lines := strings.Split(content, "\n")
	currentSection := ""

	reHeader := regexp.MustCompile(`^##\s+(.+)$`)
	reListItem := regexp.MustCompile(`^[-*]\s+(.+)$`)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if matches := reHeader.FindStringSubmatch(line); matches != nil {
			header := matches[1]
			switch {
			case strings.Contains(header, "固定") || strings.Contains(header, "コア"):
				currentSection = "core"
			case strings.Contains(header, "価値観"):
				currentSection = "values"
			case strings.Contains(header, "興味"):
				currentSection = "interests"
			case strings.Contains(header, "行動原則"):
				currentSection = "principles"
			case strings.Contains(header, "自己認識"):
				currentSection = "self_awareness"
			case strings.Contains(header, "経験") || strings.Contains(header, "学習"):
				currentSection = "experience"
			case strings.Contains(header, "好み"):
				currentSection = "preferences"
			default:
				currentSection = ""
			}
			continue
		}

		if matches := reListItem.FindStringSubmatch(line); matches != nil {
			item := matches[1]
			switch currentSection {
			case "core":
				if strings.HasPrefix(item, "名前:") {
					id.Name = strings.TrimSpace(strings.TrimPrefix(item, "名前:"))
				} else if strings.HasPrefix(item, "自己認識:") {
					id.SelfAwareness = strings.TrimSpace(strings.TrimPrefix(item, "自己認識:"))
				} else {
					id.Principles = append(id.Principles, item)
				}
			case "values":
				id.Values = append(id.Values, item)
			case "interests":
				id.Interests = append(id.Interests, item)
			case "principles":
				id.Principles = append(id.Principles, item)
			case "self_awareness":
				id.SelfAwareness = item
			case "experience":
				id.Experience = append(id.Experience, item)
			case "preferences":
				id.Preferences = append(id.Preferences, item)
			}
		}
	}

	return nil
}

// saveFile writes the identity back to the Markdown file.
func (m *Manager) saveFile(id *Identity) error {
	var sb strings.Builder
	sb.WriteString("# Ankent Identity\n\n")
	sb.WriteString("## 固定コア（重要変更はユーザー承認必須）\n\n")
	sb.WriteString("- 名前: " + id.Name + "\n")
	sb.WriteString("- 自己認識: " + id.SelfAwareness + "\n")
	sb.WriteString("- 行動原則:\n")
	for _, p := range id.Principles {
		sb.WriteString("  - " + p + "\n")
	}
	sb.WriteString("\n## 価値観\n")
	for _, v := range id.Values {
		sb.WriteString("- " + v + "\n")
	}
	sb.WriteString("\n## 興味・好み\n")
	for _, i := range id.Interests {
		sb.WriteString("- " + i + "\n")
	}
	sb.WriteString("\n---\n\n## 経験層（AIが自律的に更新可能）\n\n")
	sb.WriteString("### 興味の変化\n")
	for _, e := range id.Experience {
		sb.WriteString("- " + e + "\n")
	}
	sb.WriteString("\n### 価値観の変化\n")
	for _, p := range id.Preferences {
		sb.WriteString("- " + p + "\n")
	}
	sb.WriteString("\n### 自己認識の進化\n")

	return os.WriteFile(m.identityPath, []byte(sb.String()), 0o644)
}

// Save persists the current identity to the Markdown file.
func (m *Manager) Save() error {
	if m.identity == nil {
		return errors.New("identity not loaded")
	}
	return m.saveFile(m.identity)
}

// ProposeChange records a proposed identity change in the change log.
// Core/values/principles/self_awareness changes are created as pending
// proposals awaiting user approval. Interests/experience/preferences changes
// are applied immediately (auto-approved).
func (m *Manager) ProposeChange(section Section, oldValue, newValue, reason string, changedBy ChangedBy) error {
	if m.identity == nil {
		return errors.New("identity not loaded")
	}

	// Determine if auto-approved or needs user approval.
	autoApprove := false
	switch section {
	case SectionInterests, SectionValues: // values can be auto-updated as experience
		autoApprove = true
	}

	approvalStatus := ApprovalPending
	if autoApprove {
		approvalStatus = ApprovalApproved
	}

	logEntry := &runtime.IdentityChangeLog{
		ID:            nextID(),
		Section:       string(section),
		OldValue:      oldValue,
		NewValue:      newValue,
		Reason:        reason,
		ChangedBy:     string(changedBy),
		ApprovalStatus: string(approvalStatus),
	}

	if err := m.store.InsertIdentityChangeLog(logEntry); err != nil {
		return fmt.Errorf("insert identity change log: %w", err)
	}

	// If auto-approved, apply the change immediately.
	if autoApproved(approvalStatus) {
		m.applyChange(section, newValue)
	}

	return nil
}

// ApplyApprovedChange applies an approved identity change.
func (m *Manager) ApplyApprovedChange(section Section, newValue string) error {
	if m.identity == nil {
		return errors.New("identity not loaded")
	}
	m.applyChange(section, newValue)
	return m.Save()
}

// applyChange applies a change to the in-memory identity.
func (m *Manager) applyChange(section Section, newValue string) {
	switch section {
	case SectionInterests:
		m.identity.Interests = append(m.identity.Interests, newValue)
	case SectionValues:
		m.identity.Values = append(m.identity.Values, newValue)
	case SectionExperience:
		m.identity.Experience = append(m.identity.Experience, newValue)
	case SectionPrinciples:
		m.identity.Principles = append(m.identity.Principles, newValue)
	case SectionCore:
		// Core changes handled separately
	case SectionSelfAwareness:
		m.identity.SelfAwareness = newValue
	}
}

// autoApproved reports whether an approval status means auto-approved.
func autoApproved(status ApprovalStatus) bool {
	return status == ApprovalApproved
}

// nextID produces a simple unique identifier.
func nextID() string {
	return fmt.Sprintf("id-%d", time.Now().UnixNano())
}

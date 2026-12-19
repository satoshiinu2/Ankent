package runtime

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Store persists tasks in SQLite so they survive process restarts.
type Store struct {
	db  *sql.DB
	log *slog.Logger
}

// NewStore opens (or creates) the SQLite database at dbPath and returns a Store.
func NewStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create store dir: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("open sqlite db: %w", err)
	}

	if err := createSchema(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}

	if err := migrateToolCalls(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate tool_calls: %w", err)
	}

	return &Store{
		db:  db,
		log: slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}, nil
}

// migrateToolCalls adds columns that may be missing from older versions of the
// tool_calls table. It is idempotent: columns that already exist are skipped.
func migrateToolCalls(db *sql.DB) error {
	migrations := []struct {
		column string
		ddl    string
	}{
		{"approval_status", `ALTER TABLE tool_calls ADD COLUMN approval_status TEXT DEFAULT 'not_required'`},
		{"backend", `ALTER TABLE tool_calls ADD COLUMN backend TEXT`},
	}
	for _, m := range migrations {
		exists, err := columnExists(db, "tool_calls", m.column)
		if err != nil {
			return fmt.Errorf("check column %s: %w", m.column, err)
		}
		if exists {
			continue
		}
		if _, err := db.Exec(m.ddl); err != nil {
			return fmt.Errorf("add column %s: %w", m.column, err)
		}
	}
	return nil
}

// columnExists reports whether the given table has a column with the given name.
func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, nil
}

// Close releases the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

func createSchema(db *sql.DB) error {
	schema := `
CREATE TABLE IF NOT EXISTS tasks (
    id         TEXT PRIMARY KEY,
    type       TEXT NOT NULL,
    status     TEXT NOT NULL,
    priority   INTEGER NOT NULL DEFAULT 0,
    payload    BLOB NOT NULL,
    result     BLOB,
    error      TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_priority ON tasks(priority DESC, created_at);

CREATE TABLE IF NOT EXISTS sessions (
    id            TEXT PRIMARY KEY,
    title         TEXT,
    created_at    TEXT NOT NULL,
    last_active_at TEXT NOT NULL,
    summary       TEXT,
    status        TEXT DEFAULT 'active'
);
CREATE INDEX IF NOT EXISTS idx_sessions_last_active ON sessions(last_active_at);

CREATE TABLE IF NOT EXISTS messages (
    id          TEXT PRIMARY KEY,
    session_id  TEXT NOT NULL,
    role        TEXT NOT NULL,
    content     TEXT NOT NULL,
    timestamp   TEXT NOT NULL,
    metadata    TEXT
);
CREATE INDEX IF NOT EXISTS idx_messages_session ON messages(session_id, timestamp);

CREATE TABLE IF NOT EXISTS goals (
    id          TEXT PRIMARY KEY,
    description TEXT NOT NULL,
    status      TEXT NOT NULL,
    priority    INTEGER NOT NULL DEFAULT 0,
    source      TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL,
    completed_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_goals_status ON goals(status);

CREATE TABLE IF NOT EXISTS experiences (
    id                  TEXT PRIMARY KEY,
    type                TEXT NOT NULL,
    summary             TEXT NOT NULL,
    rationale           TEXT,
    result              TEXT,
    learning            TEXT,
    identity_consistency REAL,
    usefulness_score    REAL,
    created_at          TEXT NOT NULL,
    related_session_id  TEXT,
    related_message_id  TEXT,
    related_goal_id     TEXT
);
CREATE INDEX IF NOT EXISTS idx_experiences_created_at ON experiences(created_at);

CREATE TABLE IF NOT EXISTS autonomous_activity_results (
    id          TEXT PRIMARY KEY,
    trigger_type TEXT NOT NULL,
    summary     TEXT NOT NULL,
    details     TEXT,
    status      TEXT NOT NULL DEFAULT 'unread',
    created_at  TEXT NOT NULL,
    read_at     TEXT
);
CREATE INDEX IF NOT EXISTS idx_autonomous_activity_status ON autonomous_activity_results(status);
CREATE INDEX IF NOT EXISTS idx_autonomous_activity_created_at ON autonomous_activity_results(created_at);

CREATE TABLE IF NOT EXISTS budget_limits (
    id             TEXT PRIMARY KEY,
    scope          TEXT NOT NULL,
    metric         TEXT NOT NULL,
    limit_value    INTEGER NOT NULL,
    current_value  INTEGER NOT NULL DEFAULT 0,
    reset_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_budget_limits_scope_metric ON budget_limits(scope, metric);

CREATE TABLE IF NOT EXISTS identity_change_log (
    id              TEXT PRIMARY KEY,
    section         TEXT NOT NULL,
    old_value       TEXT,
    new_value       TEXT NOT NULL,
    reason          TEXT NOT NULL,
    changed_by      TEXT NOT NULL,
    approval_status TEXT NOT NULL DEFAULT 'pending',
    created_at      TEXT NOT NULL,
    approved_at     TEXT
);
CREATE INDEX IF NOT EXISTS idx_identity_change_log_approval ON identity_change_log(approval_status);

CREATE TABLE IF NOT EXISTS tools (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    description   TEXT NOT NULL,
    input_schema  TEXT,
    output_schema TEXT,
    permissions   TEXT,
    sandbox_required INTEGER DEFAULT 0,
    destructive   INTEGER DEFAULT 0,
    created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tools_name ON tools(name);

CREATE TABLE IF NOT EXISTS tool_calls (
    id           TEXT PRIMARY KEY,
    tool_id      TEXT NOT NULL,
    plan_step_id TEXT,
    project_id   TEXT,
    parameters   TEXT,
    status       TEXT NOT NULL,
    approval_status TEXT DEFAULT 'not_required',
    backend      TEXT,
    result       TEXT,
    error        TEXT,
    started_at   TEXT,
    completed_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_tool_calls_status ON tool_calls(status);
CREATE INDEX IF NOT EXISTS idx_tool_calls_project ON tool_calls(project_id);

CREATE TABLE IF NOT EXISTS plans (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL,
    session_id  TEXT NOT NULL,
    description TEXT NOT NULL,
    status      TEXT NOT NULL,
    priority    INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plans_project ON plans(project_id);
CREATE INDEX IF NOT EXISTS idx_plans_status ON plans(status);

CREATE TABLE IF NOT EXISTS plan_steps (
    id           TEXT PRIMARY KEY,
    plan_id      TEXT NOT NULL,
    tool_id      TEXT,
    project_id   TEXT NOT NULL,
    description  TEXT NOT NULL,
    depends_on   TEXT,
    status       TEXT NOT NULL,
    parameters   TEXT,
    result       TEXT,
    error        TEXT,
    started_at   TEXT,
    completed_at TEXT,
    created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plan_steps_plan ON plan_steps(plan_id);
CREATE INDEX IF NOT EXISTS idx_plan_steps_status ON plan_steps(status);
CREATE INDEX IF NOT EXISTS idx_plan_steps_project ON plan_steps(project_id);
`
	_, err := db.Exec(schema)
	return err
}

// Insert persists a new task. It fails if a task with the same ID already exists.
func (s *Store) Insert(task *Task) error {
	const q = `INSERT INTO tasks (id, type, status, priority, payload, result, error, created_at, updated_at)
               VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.Exec(q, task.ID, task.Type, task.Status, task.Priority, task.Payload, task.Result, task.Error,
		task.CreatedAt.Format(time.RFC3339Nano), task.UpdatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert task %s: %w", task.ID, err)
	}
	s.log.Info("task inserted", "id", task.ID, "type", task.Type, "status", task.Status, "priority", task.Priority)
	return nil
}

// Get loads a task by ID, returning ErrTaskNotFound when absent.
func (s *Store) Get(id string) (*Task, error) {
	const q = `SELECT id, type, status, priority, payload, result, error, created_at, updated_at
               FROM tasks WHERE id = ?`
	task := &Task{}
	var result, errMsg sql.NullString
	var createdAt, updatedAt string
	if err := s.db.QueryRow(q, id).Scan(&task.ID, &task.Type, &task.Status, &task.Priority,
		&task.Payload, &result, &errMsg, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrTaskNotFound
		}
		return nil, fmt.Errorf("query task %s: %w", id, err)
	}
	if result.Valid {
		task.Result = []byte(result.String)
	}
	if errMsg.Valid {
		task.Error = errMsg.String
	}
	var err error
	task.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at for task %s: %w", id, err)
	}
	task.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return nil, fmt.Errorf("parse updated_at for task %s: %w", id, err)
	}
	return task, nil
}

// Update persists changes to an existing task.
func (s *Store) Update(task *Task) error {
	_, err := s.Get(task.ID)
	if err != nil {
		return err
	}

	const q = `UPDATE tasks SET type = ?, status = ?, priority = ?, payload = ?, result = ?, error = ?,
               updated_at = ? WHERE id = ?`
	_, err = s.db.Exec(q, task.Type, task.Status, task.Priority, task.Payload, task.Result, task.Error,
		task.UpdatedAt.Format(time.RFC3339Nano), task.ID)
	if err != nil {
		return fmt.Errorf("update task %s: %w", task.ID, err)
	}
	s.log.Info("task updated", "id", task.ID, "status", task.Status, "priority", task.Priority)
	return nil
}

// List returns all tasks, optionally filtered by status. Results are ordered
// by priority (higher first) and then creation time.
func (s *Store) List(status TaskStatus) ([]*Task, error) {
	var rows *sql.Rows
	var err error
	if status == "" {
		rows, err = s.db.Query(`SELECT id, type, status, priority, payload, result, error, created_at, updated_at
		                        FROM tasks ORDER BY priority DESC, created_at`)
	} else {
		rows, err = s.db.Query(`SELECT id, type, status, priority, payload, result, error, created_at, updated_at
		                        FROM tasks WHERE status = ? ORDER BY priority DESC, created_at`, status)
	}
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		t := &Task{}
		var result, errMsg sql.NullString
		var createdAt, updatedAt string
		if err := rows.Scan(&t.ID, &t.Type, &t.Status, &t.Priority, &t.Payload, &result, &errMsg, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		if result.Valid {
			t.Result = []byte(result.String)
		}
		if errMsg.Valid {
			t.Error = errMsg.String
		}
		if t.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		if t.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
			return nil, fmt.Errorf("parse updated_at: %w", err)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, nil
}

// Delete removes a task by ID.
func (s *Store) Delete(id string) error {
	const q = `DELETE FROM tasks WHERE id = ?`
	res, err := s.db.Exec(q, id)
	if err != nil {
		return fmt.Errorf("delete task %s: %w", id, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrTaskNotFound
	}
	s.log.Info("task deleted", "id", id)
	return nil
}

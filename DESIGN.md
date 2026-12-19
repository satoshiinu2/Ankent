# Ankent Design

> Discover. Think. Plan. Execute. Evolve.

This document describes the architecture of Ankent, a persistent, autonomous,
personality-driven AI companion inspired by Muse. It is kept in sync with the
implementation.

## 1. Overview

Ankent is not merely a task execution system or an LLM API wrapper. It is a
persistent AI that maintains a consistent identity and personality, remembers
conversations and experiences, reasons and makes decisions, develops interests
and forms its own goals, and interacts naturally with users through a CLI
interface.

The initial primary interface is CLI. The first user-facing experience is an
interactive conversational AI, not a task execution demonstration.

NVIDIA NIM is an inference backend, not the identity or intelligence of Ankent
itself.

Ankent goes beyond answering: when a user request requires actual work
(creating code, documents, running commands, producing artifacts), Ankent
decomposes the request into a plan, executes it through isolated tools, manages
the resulting artifacts, and verifies the outcome before reporting back.

Ankent maintains long-term projects across multiple sessions. When a user
returns to a previous project (e.g., "pygameで2D化して" for a Python RPG
created earlier), Ankent understands the project's current state and extends it
rather than starting from scratch.

## 2. Architecture Principles

Responsibilities are conceptually separate:

- **Identity and personality** — who Ankent is
- **Memory and knowledge** — what Ankent remembers
- **Cognition and reasoning** — how Ankent thinks
- **Motivation and goal formation** — what drives Ankent
- **Perception and observation** — how Ankent senses input
- **Planning and scheduling** — when Ankent acts
- **Action and execution** — what Ankent does
- **Evaluation and reflection** — how Ankent improves
- **CLI interaction** — how Ankent communicates

Personality is not implemented solely as a static system prompt. Persistent
identity, memory, goals, and runtime state have explicit representations.

The cognitive system is not coupled directly to a specific LLM provider. A
provider abstraction (`internal/llm`) allows interchangeable inference backends.

The cognitive system is not coupled directly to a specific tool or execution
environment. Tool Registry, Sandbox, and Action Executor are swappable
abstractions so Ankent can work with different capabilities without core
changes.

The cognitive system is not coupled directly to a specific workspace or project
layout. Project Management is an abstraction so Ankent can work with different
project structures and workspace locations.

## 3. Components

| Component | Package | Responsibility |
|-----------|---------|---------------|
| **CLI** | `cmd/ankent` | Interactive conversational interface, REPL loop, command handling |
| **Session Manager** | `internal/session` | Session creation/resumption, context window building, message persistence |
| **Cognitive Core** | `internal/cognitive` | Central orchestrator: think → plan → act → evaluate cycle; decides conversation vs work |
| **Cognition Engine** | `internal/cognition` | Input interpretation, reasoning, response generation |
| **Identity Manager** | `internal/identity` | Identity/personality management, change approval flow |
| **Memory Manager** | `internal/memory` | Versioned Markdown knowledge/experience store |
| **Motivation Engine** | `internal/motivation` | Interests, curiosity, self-formed goals, autonomy triggers |
| **Evaluation Engine** | `internal/evaluation` | Conditional evaluation: accuracy, usefulness, consistency, gap analysis; plan-vs-actual verification |
| **LLM Provider** | `internal/llm` | Inference backend abstraction (interface) |
| **NVIDIA NIM Client** | `internal/nim` | OpenAI-compatible chat client implementing `runtime.Executor` and `llm.Provider` |
| **Task Runtime** | `internal/runtime` | Task model, state machine, SQLite store, agent, coordinator (existing, preserved) |
| **Coordinator** | `internal/runtime` | Task creation, priority scheduling, agent assignment (existing, redefined) |
| **Tool Registry** | `internal/tool` | Manages available tools, their signatures, permissions; LLM-aware tool definitions |
| **Planner** | `internal/planner` | Decomposes user requests into work units with dependencies and execution order |
| **Action Executor** | `internal/action` | Executes tools from Tool Registry; async, cancel, timeout support; returns results to Cognitive Core |
| **Sandbox** | `internal/sandbox` | Isolated environment for code generation/execution; file, process, network permission control; resource limits |
| **Artifact Management** | `internal/artifact` | Manages generated code/docs/images; project-artifact association; versioning and generation history |
| **Project Management** | `internal/project` | Manages long-term projects across sessions; workspace context; project state; Project Context Builder |

## 4. Data Flow

### 4.1 Conversation Flow (user input, chat-only)

```
User input
    │
    ▼
CLI (REPL)
    │
    ▼
Session Manager (context window building)
    ├─ Recent 8 turns (raw, from messages table)
    ├─ Session summary (long-term memory)
    ├─ Identity (from identity.md)
    ├─ Active goals (from goals table)
    ├─ Long-term memory excerpts
    └─ Project Context (if project identified via Project Context Builder)
    │
    ▼
Cognitive Core
    ├─ Decides: conversation response OR actual work
    ├─ Identity Manager (tone, constraints)
    ├─ Memory Manager (past conversations, long-term memory)
    ├─ Motivation Engine (related goals, interests)
    │
    ▼ (conversation path)
Cognition Engine (reasoning, response generation)
    │
    ├─ LLM Provider (NVIDIA NIM)
    │
    ▼
Evaluation Engine (conditional: complex reasoning, failure, user correction)
    │
    ├─ Memory Manager (evaluation result saved as experience)
    │
    ▼
CLI (response displayed to user)
    │
    ▼
Session Manager (messages persisted to SQLite)
```

### 4.2 Work/Artifact Generation Flow (user input requires actual work)

```
User input (e.g., "Create a Python RPG" or "pygameで2D化して")
    │
    ▼
CLI (REPL)
    │
    ▼
Session Manager (context window building)
    │
    ▼
Project Context Builder (internal/project)
    ├─ Identify related project from request + workspace scan
    ├─ Load project state (files, git status, build config, last work)
    ├─ If no project exists: create new project
    └─ Pass Project Context to Cognitive Core
    │
    ▼
Cognitive Core (work mode)
    ├─ Cognition Engine: interpret request with project context
    ├─ Planner: decompose into Plan with PlanSteps (spec → code → test → run)
    │   └─ Associate Plan with Project
    │
    ▼
Tool Registry (LLM discovers available tools)
    │
    ▼ (for each PlanStep, in dependency order)
Action Executor
    ├─ Select tool from Tool Registry
    ├─ Check Workspace Permissions (project workspace vs external/destructive)
    ├─ Request permission from Runtime if needed
    ├─ Sandbox: execute in isolated environment (file/process/network limits)
    │
    ▼
Artifact Management
    ├─ Store generated files as Artifacts with project_id
    ├─ Associate artifacts with PlanStep, Session, and Project
    │
    ▼
Evaluation Engine (plan vs actual verification)
    ├─ Compare Plan with ExecutionResult
    ├─ Verify build/test results
    ├─ If failed: cause analysis → Planner replans → re-execute
    ├─ If success: record as Experience; update Project state
    │
    ▼
Project Management (update project state)
    ├─ Update file structure, git status, last work timestamp
    ├─ Mark completed PlanSteps
    │
    ▼
CLI (report artifacts and execution results to user)
    │
    ▼
Session Manager (messages and artifacts persisted to SQLite)
```

### 4.3 Work Continuity Flow (resuming work across sessions)

```
User returns to previous project (e.g., "続きをやって")
    │
    ▼
Project Context Builder
    ├─ Load project by ID or name
    ├─ Verify current workspace state (files exist, git status matches)
    ├─ Load active Plan and pending PlanSteps
    ├─ Load related Artifacts and their versions
    └─ Pass verified Project Context to Cognitive Core
    │
    ▼
Cognitive Core (resume mode)
    ├─ Review persisted state: Plan status, PlanStep statuses, ToolCall statuses
    ├─ Confirm workspace state matches expectations
    ├─ Resume from last completed PlanStep
    │
    ▼
(continues with Work/Artifact Generation Flow from step 4.2)
```

### 4.4 Autonomous Activity Flow (existing, preserved)

```
Timer / goal change / issue detection / internal state change
    │
    ▼
Cognitive Core (autonomous mode)
    ├─ Motivation Engine (select priority goal)
    ├─ Memory Manager (related experience)
    │
    ▼
Cognition Engine (plan)
    │
    ├─ Budget check (API calls, tokens, execution time)
    │
    ▼
Task Runtime (create task → coordinator → agent → executor)
    │
    ├─ Result stored in autonomous_activity_results (status: unread)
    │
    ▼
Evaluation Engine (evaluate result)
    │
    ▼
Memory Manager (save as experience)
```

## 5. Data Models

### 5.1 Identity

Stored in `identity.md` (human-editable Markdown) with a change log in SQLite.

| Layer | Contents | Change Approval |
|-------|----------|----------------|
| Core | Name, self-awareness, principles | User approval required |
| Values | Honesty, curiosity, cooperation | User approval required |
| Interests | Topics of interest | AI autonomous update |
| Experience | Learned experiences | AI autonomous update |
| Preferences | User preferences | AI autonomous update |

All changes recorded in `identity_change_log` with approval status
(pending/approved/rejected).

### 5.2 Session

| Field | Description |
|-------|-------------|
| id | Session identifier |
| title | Auto-generated, user-changeable |
| created_at | Creation timestamp |
| last_active_at | Last activity timestamp |
| summary | Session summary for long-term memory |
| status | active / archived |

### 5.3 Context Window

Default composition (priority order):
1. Identity (from identity.md)
2. Current goals (active goals)
3. Recent turns: 8 raw turns (configurable, token-limited)
4. Session summary
5. Long-term memory excerpts
6. Project Context (if a project is identified)

### 5.4 Project

| Field | Description |
|-------|-------------|
| id | Project identifier |
| name | Human-readable project name (e.g., "python-rpg") |
| workspace_path | Filesystem path to the project workspace |
| language | Programming language (e.g., "Python") |
| framework | Framework (e.g., "pygame", "fastapi") |
| file_structure | JSON describing key files and directories |
| build_command | Command to build the project (optional) |
| test_command | Command to run tests (optional) |
| run_command | Command to run the project (optional) |
| git_status | Last known git status summary |
| last_work_at | Timestamp of last work session |
| status | active / archived / paused |

### 5.5 Project Context (runtime object)

| Field | Description |
|-------|-------------|
| project | Project model (full details) |
| current_files | List of files currently in workspace with hashes |
| recent_changes | Recent file modifications from git or file watcher |
| active_plans | Plans associated with this project (active/paused) |
| related_artifacts | Artifacts produced for this project |
| workspace_permissions | Permissions granted for this workspace |

### 5.6 Tool

| Field | Description |
|-------|-------------|
| id | Tool identifier |
| name | Human-readable name (e.g., "file_write", "code_exec") |
| description | What the tool does |
| input_schema | JSON Schema for tool parameters |
| output_schema | JSON Schema for tool results |
| permissions | Required permissions (file_read, file_write, process_exec, network) |
| sandbox_required | Whether execution must run inside Sandbox |
| destructive | Whether the tool can cause irreversible changes |

### 5.7 ToolCall

| Field | Description |
|-------|-------------|
| id | Tool call identifier |
| tool_id | Reference to Tool |
| plan_step_id | Reference to PlanStep (if part of a plan) |
| project_id | Reference to Project (if associated with a project) |
| parameters | Tool input parameters (JSON) |
| status | pending / running / completed / failed / cancelled |
| result | Tool output (JSON) |
| error | Error message if failed |
| started_at | Timestamp |
| completed_at | Timestamp |

### 5.8 Plan

| Field | Description |
|-------|-------------|
| id | Plan identifier |
| project_id | Reference to Project |
| session_id | Reference to Session (where plan was created) |
| description | What the plan aims to achieve |
| status | active / completed / abandoned / paused |
| priority | Execution priority |
| created_at | Timestamp |
| updated_at | Timestamp |

### 5.9 PlanStep

| Field | Description |
|-------|-------------|
| id | Step identifier |
| plan_id | Reference to Plan |
| tool_id | Reference to Tool (or null for reasoning steps) |
| project_id | Reference to Project (denormalized for easy lookup) |
| description | What this step does |
| depends_on | List of PlanStep IDs this step depends on |
| status | pending / running / completed / failed / cancelled |
| parameters | Tool input parameters |
| result | Step output |
| error | Error message if failed |
| started_at | Timestamp |
| completed_at | Timestamp |

### 5.10 Artifact

| Field | Description |
|-------|-------------|
| id | Artifact identifier |
| project_id | Reference to Project (maintains association across sessions) |
| session_id | Reference to Session (where artifact was created) |
| plan_step_id | Reference to PlanStep (optional) |
| name | Artifact name (e.g., "main.py", "README.md") |
| type | Artifact type (code, document, image, binary) |
| path | Storage path (relative to project workspace) |
| content_hash | Hash for integrity/versioning |
| version | Version number |
| created_at | Timestamp |

### 5.11 ArtifactVersion

| Field | Description |
|-------|-------------|
| id | Version identifier |
| artifact_id | Reference to Artifact |
| version_number | Version sequence |
| content_hash | Hash of this version |
| created_at | Timestamp |
| change_reason | Why this version was created |

### 5.12 SandboxSession

| Field | Description |
|-------|-------------|
| id | Sandbox session identifier |
| project_id | Reference to Project (optional) |
| status | active / terminated |
| permissions | Granted permissions (file_read, file_write, process_exec, network) |
| resource_limits | CPU, memory, execution time limits |
| started_at | Timestamp |
| ended_at | Timestamp |

### 5.13 ExecutionResult

| Field | Description |
|-------|-------------|
| id | Result identifier |
| tool_call_id | Reference to ToolCall |
| project_id | Reference to Project (optional) |
| status | success / failure / partial |
| output | Standard output |
| error | Standard error or exception |
| verification_passed | Whether Evaluation confirmed success |
| created_at | Timestamp |

### 5.14 WorkspacePermission

| Field | Description |
|-------|-------------|
| id | Permission entry identifier |
| project_id | Reference to Project |
| path_pattern | Path pattern this permission applies to |
| allowed_operations | List of allowed operations (read, write, execute, delete) |
| requires_approval | Whether each operation requires explicit approval |
| created_at | Timestamp |

### 5.15 Other Models (existing)

- **Message**: role, content, timestamp, metadata (JSON)
- **Goal**: description, status, priority, source (curiosity/issue/user_request)
- **Experience**: type, summary, rationale, result, learning, scores
- **AutonomousActivityResult**: trigger_type, summary, status (unread/read)
- **BudgetLimit**: scope, metric, limit_value, current_value, reset_at
- **Task** (existing): id, type, status, priority, payload, result, error

## 6. Policies

### 6.1 Conversation vs Work Distinction

Cognitive Core determines whether a user input requires:
- **Conversation only**: Answer directly via Cognition Engine + LLM Provider
- **Actual work**: Trigger Project Context → Planner → Action Executor → Sandbox → Artifact Management → Evaluation flow

This distinction is made by Cognition Engine analyzing the request intent (e.g., "create", "build", "implement", "run", "write code" indicates work; "what is", "explain", "hello" indicates conversation).

### 6.2 Project Context

When a new request is received:
1. **Project Context Builder** examines the request text and current workspace
2. It identifies related projects by matching keywords, workspace paths, or project names
3. If a related project exists, its full context (files, git status, build config, last work) is loaded
4. If no project exists but work is implied, a new project is created
5. The Project Context is passed to Cognitive Core along with the conversation context
6. Project state is verified against actual filesystem state before work begins (not inferred from conversation alone)

### 6.3 Identity Change Approval

- Core values, principles, important self-awareness: user approval required
- Interests, experience, learning: AI autonomous update (auto-approved)
- Temporary goals, preferences: AI autonomous update
- All changes logged with approval status; pending changes await user approval

### 6.4 Session Context

- Default: latest 8 turns (raw)
- Token limit AND turn count limit (both enforced)
- Per-model context upper limit configurable
- Old conversations summarized/compressed when exceeding context length
- Original conversation text persisted in SQLite (not summary-only)

### 6.5 Session Title

- Auto-generated by default (as a byproduct of inference, not extra API call)
- User can manually change via `/session` command

### 6.6 Autonomous Activity Notification

At next startup, show:
- Unread count
- Concise summary of activities
- Execution date/time
- Success/failure status

Details available via `/activity` command. Not all logs shown at startup.

### 6.7 Evaluation Threshold

Evaluation is conditionally triggered, not for every turn:

**Evaluation targets (conversation):**
- Complex reasoning/planning completion
- Task/tool execution
- Failures or unexpected results
- User corrections or clear feedback
- Important identity change proposals

**Evaluation targets (work/artifact generation):**
- Every PlanStep completion (plan vs actual verification)
- Build/test results verification
- Artifact integrity check

**Not evaluated:** Simple chat or greetings

**Method:** Rule-based triggers + LLM evaluation combined. No simple negative-word
string matching for determining evaluation targets.

### 6.8 Workspace Permissions

Workspace permissions distinguish between three zones:

| Zone | Description | Approval Required |
|------|-------------|-------------------|
| **Project Workspace** | Within the project's declared workspace_path | No (for normal dev: read, write, edit) |
| **Project-External** | Outside project workspace but within user's home | Yes (explicit approval per operation) |
| **Destructive** | File deletion, system changes, network writes, process termination | Yes (always) |

- Normal development within a project workspace (file creation, editing, building, testing) proceeds without per-operation approval
- Project-external changes require explicit user approval before each operation
- Destructive operations always require explicit user approval regardless of zone
- Each ToolCall records its path, operation, zone, and approval status
- Users can review and adjust workspace permissions via CLI

### 6.9 Destructive Operations Approval

Operations classified as destructive:
- File deletion or overwriting existing files outside project workspace
- Process termination
- Network writes to external endpoints
- System configuration changes

For destructive operations:
1. Action Executor pauses and requests user approval via CLI
2. User can approve, reject, or modify the operation
3. Approval/rejection is recorded in tool_call audit
4. Without approval, the PlanStep remains pending

### 6.10 Budget Exceeded Behavior

- LLM-requiring autonomous activities stop
- Ankent itself does NOT exit; maintains:
  - CLI status check
  - Conversation/activity history viewing
  - Settings changes
  - State persistence
  - Safe shutdown processing
- Processing interrupted at safe points, state saved
- Can resume when budget recovers
- No automatic provider switching or limit ignoring when over budget

### 6.11 Work Continuity

Work can continue across multiple sessions:

1. **State Persistence**: Plan status, PlanStep statuses, ToolCall statuses, Artifact versions, Project state are all persisted in SQLite
2. **State Verification on Resume**: Before resuming, Project Context Builder verifies:
   - Project workspace still exists at workspace_path
   - Key files from file_structure still exist
   - Git status matches expectations (or notes changes)
   - Active PlanSteps are still valid
3. **Resumption**: Cognitive Core reviews verified state and continues from the last completed PlanStep
4. **Interruption**: Work can be interrupted at safe points (between PlanSteps); state is saved before interruption
5. **CLI Control**: Users can explicitly pause/resume work via CLI commands

### 6.12 Result Recording

- Not only artifacts but also execution results and verification results are recorded
- ExecutionResult captures stdout, stderr, exit codes, verification status
- Failed work is not marked complete; Evaluation determines success/failure
- Replanning is triggered automatically on failure

## 7. Configuration

Configuration is read from environment variables, with optional `.env` file
support. The `internal/config` package loads `.env` at startup; variables already
set in the environment take precedence over values in `.env`.

| Variable | Purpose | Default |
|----------|---------|---------|
| `ANKENT_DB` | SQLite database path | `./data/ankent.db` |
| `ANKENT_IDENTITY_FILE` | Identity Markdown file path | `./identity.md` |
| `ANKENT_SESSION_ID` | Resume specific session | (none) |
| `ANKENT_SESSION_TITLE` | Title for new session | (auto-generated) |
| `ANKENT_PROJECT_DIR` | Default project workspace directory | `./projects` |
| `ANKENT_SANDBOX_DIR` | Sandbox working directory | `./sandbox` |
| `ANKENT_ARTIFACT_DIR` | Artifact storage directory | `./artifacts` |
| `NVIDIA_API_KEY` | NVIDIA NIM API key (required) | (none) |
| `NVIDIA_BASE_URL` | NIM API base URL | `https://integrate.api.nvidia.com/v1` |
| `NVIDIA_MODEL` | Model name | (none) |
| `NVIDIA_TIMEOUT` | HTTP request timeout | `300s` |
| `NVIDIA_STREAM` | Enable streaming (SSE) | `false` |
| `NVIDIA_MAX_TOKENS` | Maximum tokens in response | (none) |

Budget configuration is stored in SQLite (`budget_limits` table) with defaults:
- cycle/api_calls: 50, cycle/tokens: 100000, cycle/execution_seconds: 300
- day/api_calls: 500, day/tokens: 1000000

Sandbox resource limits (configurable via environment or SQLite):
- Max execution time per tool call: 300s
- Max memory per sandbox: 512MB
- Max file size per write: 10MB

## 8. Existing Code Preservation

The following existing components are preserved without modification:

| Component | Package | Status |
|-----------|---------|--------|
| Task model & state machine | `internal/runtime/task.go` | Preserved, `NextID()` added |
| Executor interface & Agent | `internal/runtime/agent.go` | Preserved |
| Runtime | `internal/runtime/runtime.go` | Preserved |
| Coordinator | `internal/runtime/coordinator.go` | Preserved, redefined scope |
| Store (SQLite) | `internal/runtime/store.go` | Preserved, schema extended |
| Memory System | `internal/memory/` | Preserved |
| Autonomous Loop | `internal/loop/` | Preserved |
| Configuration | `internal/config/` | Preserved |
| NIM Client | `internal/nim/client.go` | Preserved, refactored for shared HTTP logic |

New store tables added in separate files:
- `sessions.go`, `messages.go`, `goals.go`, `experiences.go`
- `autonomous_activities.go`, `budget.go`, `identity_changes.go`

New store tables for work/artifact generation:
- `tools.go` — Tool registry
- `tool_calls.go` — Tool call records (includes project_id)
- `plans.go` — Plan definitions (includes project_id)
- `plan_steps.go` — Plan steps with dependencies (includes project_id)
- `artifacts.go` — Artifact definitions (includes project_id)
- `artifact_versions.go` — Artifact version history
- `sandbox_sessions.go` — Sandbox session records (includes project_id)
- `execution_results.go` — Execution results (includes project_id)
- `projects.go` — Project definitions (NEW)
- `workspace_permissions.go` — Workspace permission entries (NEW)

## 9. CLI Requirements

Running `ankent` starts an interactive session. The CLI supports:

- Multi-turn conversation via REPL loop
- Persistent conversation context (SQLite-backed)
- Natural language interaction
- Graceful session termination (`/exit`, Ctrl+C)
- Clear error reporting (structured logging)
- Work interruption and resumption
- Artifact listing and inspection
- Tool approval for destructive operations (`/approve`, `/execution`, `/cancel`)
- Execution monitoring and control (`/execution`, `/cancel`, `/approve`)
- Project listing and workspace management

The default execution does NOT run a one-shot demo and immediately exit.

Special commands: `/exit`, `/help`, `/session`, `/sessions`, `/goal`, `/identity`, `/budget`, `/activity`, `/plan`, `/execution`, `/cancel`, `/approve`, `/artifact`, `/tool`, `/project`

## 10. Implementation Phases

| Phase | Focus | Status |
|-------|-------|--------|
| Phase 0 | Design confirmation (this document) — current | — |
| Phase 1 | LLM provider abstraction + NIM adaptation + interactive CLI | ✅ Complete |
| Phase 2 | Identity / Personality | ✅ Complete |
| Phase 3 | Memory Layer extension (sessions, messages, goals) | ✅ Complete |
| Phase 4 | Motivation / Autonomous activity / Budget | ✅ Complete |
| Phase 5 | Evaluation / Introspection | ✅ Complete |
| Phase 6 | Integration and CLI completion | ✅ Complete |
| Phase 7 | Tool Registry + Planner (work decomposition) | ✅ Complete |
| Phase 8 | Action Executor + Sandbox (isolated execution) | ✅ Complete |
| Phase 9 | Artifact Management (versioned artifact storage) | 📝 Designed |
| Phase 10 | Enhanced Evaluation (plan-vs-actual verification, replanning) | 📝 Designed |
| Phase 11 | Project Management + Work Continuity | 📝 Designed |
| Phase 12 | Integration: conversation → project context → work → artifacts → verification | 📝 Designed |

Phases 1-8 are implemented. Phases 9-12 are designed in this document and await implementation.

### 10.1 Phase 7: Tool Registry + Planner (Implemented)

Phase 7 introduces the ability to decompose user requests into executable work units (Plans) made of steps (PlanSteps) that reference tools from the Tool Registry.

**Tool Registry** (`internal/tool`):
- Separates tool definition from execution (execution is Phase 8 / Action Executor).
- `Registry` manages tools by ID and name, with CRUD operations (`Register`, `Get`, `GetByID`, `GetByName`, `List`, `Update`, `Delete`).
- `ValidateTool` rejects invalid tool definitions (empty name, malformed JSON Schema input/output schemas, unknown permission zones).
- `Register` rejects duplicate tool names (`ErrDuplicateTool`).
- `LLMDefinitions()` emits LLM-aware tool definitions in JSON Schema function-calling format for the planner.
- `CheckPermission` / `ClassifyZone` enforce permission zones: `ZoneProject`, `ZoneProjectExternal`, `ZoneDestructive`.
- `DefaultTools()` provides five built-in tools: `file_read`, `file_write`, `code_exec`, `network_request`, `memory_search`.
- `LoadFromStore` hydrates the registry from SQLite (`tools` table).
- Persistence: `tools` and `tool_calls` tables in SQLite (WAL mode, foreign keys on).
- Covered by `internal/tool/registry_test.go` (10 tests).

**Planner** (`internal/planner`):
- `Decompose` takes a user request and creates a `Plan` with `PlanStep`s, using either LLM-based or heuristic decomposition.
- Heuristic decomposition (`buildSteps`) detects intent keywords (read/write/exec/network) and chains steps with dependencies.
- LLM-based decomposition (`decomposeWithLLM`) prompts the LLM to emit a JSON plan, resolves tool names to IDs, rejects forward references (`depends_on` must reference earlier step indices), and validates parameters.
- `validateSteps` checks: all tool IDs exist, no circular dependencies (DFS-based `detectCycles`), all `depends_on` references resolve to known steps.
- `GetReadySteps` returns pending steps whose dependencies are all completed.
- `MarkStepCompleted` / `MarkStepFailed` transition step state; `Replan` creates a successor plan marking the original abandoned.
- `IsPlanComplete` / `PlanHasFailure` report plan lifecycle state.
- Persistence: `plans` and `plan_steps` tables in SQLite; `PlanStepStatus` state machine with terminal states (completed/failed/cancelled).
- Covered by `internal/planner/planner_test.go` (12 tests).

**Cognitive Core integration** (`internal/cognitive/core.go`):
- `Core` holds `toolReg *tool.Registry` and `planner *planner.Planner`, initialized lazily in `ensureInitialized` with default tools.
- Plan methods: `CreatePlan`, `GetPlan`, `GetPlanSteps`, `GetReadySteps`, `MarkStepCompleted`, `MarkStepFailed`, `IsPlanComplete`.

**CLI** (`cmd/ankent/main.go`):
- `/plan` — lists all plans.
- `/plan <id>` — shows plan details and steps with status markers.

## 10.2 Phase 8: Action Executor + Sandbox (Implemented)

Phase 8 introduces the ability to execute plan steps through isolated tools with async execution, cancel, timeout, permission/approval policy, and SQLite persistence.

**Action Executor** (`internal/action`):
- `ActionExecutor` executes tool calls from the Tool Registry through a Sandbox Backend.
- `Execute` validates the tool call, checks policy, persists a `ToolCall` to SQLite, and (if no approval required) starts asynchronous execution.
- `Approve` marks a pending-approval call as approved and starts its execution.
- `Cancel` requests cancellation of a running execution.
- `WaitFor` blocks until an execution reaches a terminal state or times out.
- `GetExecution` / `ListExecutions` expose persisted execution records.
- `IsRunning` reports whether an execution is currently in-flight in this process instance.
- Double-execution prevention: each `Execute` generates a fresh call ID; the store's primary key constraint prevents reuse.
- Async execution via goroutine; each execution updates the store with running → terminal status, result, error, backend, and timestamps.
- Approval gating: destructive tools and project-external paths require `ApprovalPending` before execution starts.
- `Policy` struct (`internal/action/policy.go`) classifies calls into permission zones (`ZoneProject`, `ZoneProjectExternal`, `ZoneDestructive`) and determines approval requirements.
- Persistence: `tool_calls` table extended with `backend` and `approval_status` columns; `migrateToolCalls()` handles idempotent schema migration.
- Covered by `internal/action/action_test.go` (10 tests): normal execution, invalid params, unregistered tool, destructive approval, approve-then-execute, cancel, command failure, double execution, list executions, persistence/restore, running calls not auto-resumed.

**Sandbox** (`internal/sandbox`):
- `Backend` interface: `Execute`, `Cancel`, `IsRunning`, `ID`, `SecurityLevel`.
- `ProcessBackend` (`internal/sandbox/backend.go`): executes commands as child processes via `os/exec`; process-level isolation (NOT a strong security boundary); enforces timeout via context; propagates cancellation to child process.
- `ContainerBackend` / `VMBackend`: designed (interface + config structures) but not implemented; return `ErrNotImplemented`.
- `Spec` describes a single execution (command, args, workdir, env, timeout, resource limits).
- `Result` captures status, stdout, stderr, exit code, timestamps, backend.
- `SecurityLevel` values: `none`, `process`, `container`, `vm`.
- `ValidateWorkDir` and `SanitizeEnv` helper functions.
- Covered by `internal/sandbox/sandbox_test.go` (12 tests): execute, command not found, timeout, cancel, cancel not found, security level, container not implemented, VM not implemented, validate workdir, new result, terminal statuses, sandbox dir creation.

**Cognitive Core integration** (`internal/cognitive/core.go`):
- `Core` holds `actionExec *action.ActionExecutor`, initialized lazily in `ensureInitialized` with a `ProcessBackend`.
- `ExecutePlanStep(planStepID)` — gets the plan step and plan, marks the step running, executes through the Action Executor, waits for completion (when no approval required), and updates the step status to completed/failed based on the result. If approval is required, returns the pending call for later approval.
- `ApproveExecution(id)` — approves a pending-approval execution and starts it.
- `GetExecution(id)` / `ListExecutions(status, projectID)` / `CancelExecution(id)` — delegate to the Action Executor.

**CLI** (`cmd/ankent/main.go`):
- `/execution` — lists all executions.
- `/execution <id>` — shows execution details (tool, status, approval, parameters, result, error, backend).
- `/cancel <id>` — requests cancellation of a running execution.
- `/approve <id>` — approves a pending-approval execution and starts it.

## 11. Test Plan

### 11.1 Test Status by Package

| Phase | Package | Status | Unit Tests | Integration Tests | Test Adequacy |
|-------|---------|--------|------------|-------------------|---------------|
| 1 | `internal/llm` | Implemented | ❌ None | ❌ None | **Not tested** — interface only |
| 1 | `internal/nim` | Implemented | ✅ 13 tests | ❌ None | Unit tested; no integration with Cognitive Core |
| 1 | `internal/config` | Implemented | ✅ 1 test | ❌ None | Unit tested |
| 2 | `internal/identity` | Implemented | ❌ None | ❌ None | **Not tested** |
| 3 | `internal/session` | Implemented | ❌ None | ❌ None | **Not tested** |
| 3 | `internal/memory` | Implemented (existing) | ✅ 4 tests | ❌ None | Unit tested |
| 4 | `internal/motivation` | Implemented | ❌ None | ❌ None | **Not tested** |
| 4 | `internal/loop` | Implemented (existing) | ✅ 3 tests | ❌ None | Unit tested |
| 5 | `internal/evaluation` | Implemented | ❌ None | ❌ None | **Not tested** |
| 6 | `internal/cognitive` | Implemented | ❌ None | ❌ None | **Not tested** |
| 6 | `cmd/ankent` | Implemented | ❌ None | ❌ None | **Not tested** |
| — | `internal/runtime` | Implemented (existing) | ✅ 21 tests | ❌ None | Unit tested |
| 7 | `internal/tool` | Implemented | ✅ 10 tests | ✅ SQLite (store) | Unit tested; registry + CRUD |
| 7 | `internal/planner` | Implemented | ✅ 12 tests | ✅ SQLite (store) | Unit tested; decomposition, validation, cycle detection |
| 7 | `internal/cognitive` | Implemented | ❌ None | ❌ None | Plan methods wired; not unit tested |
| 8 | `internal/action` | Implemented | ✅ 10 tests | ✅ SQLite (store) | Unit tested; execution, cancel, approval, persistence |
| 8 | `internal/sandbox` | Implemented | ✅ 12 tests | ❌ None | Unit tested; process backend, container/VM stubs |

### 11.2 "Implemented" vs "Thoroughly Tested"

**Implemented but minimally tested** (Phases 1-6):
- The code compiles and existing tests pass (42 tests total)
- However, none of the new packages (llm, identity, session, cognition, motivation, evaluation, cognitive) have unit tests
- No integration tests exist between components
- CLI behavior (REPL loop, command handling, error reporting) is untested

**Test gaps to address before Phase 7:**
1. Unit tests for `internal/identity` — identity loading, parsing, change approval flow
2. Unit tests for `internal/session` — session CRUD, context window building
3. Unit tests for `internal/cognition` — intent classification, response generation
4. Unit tests for `internal/motivation` — goal creation, autonomy trigger detection
5. Unit tests for `internal/evaluation` — conditional evaluation triggers, scoring
6. Unit tests for `internal/cognitive` — conversation vs work decision, orchestration
7. Integration tests for Cognitive Core + Session + Identity + Evaluation
8. CLI integration tests (REPL commands, session persistence)

### 11.3 Test Plan for Phases 7-12

When implementing Phases 7-12, each package should include:
- Unit tests for core logic (tool matching, plan decomposition, sandbox permission checks)
- Integration tests with Cognitive Core and SQLite persistence
- CLI command tests for new `/project` and related commands

## 12. Future Work

- Sandbox isolation backends (process/container/VM) for secure execution
- More sophisticated context summarization
- Multi-modal input support
- Distributed operation across nodes
- Additional built-in tools (file operations, code execution, git, etc.)

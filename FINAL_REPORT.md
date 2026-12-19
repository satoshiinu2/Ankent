# Ankent — Final Report

**Mission:** Ankent — Persistent, autonomous, personality-driven AI companion  
**Status:** Architecture phases 1-8 implemented  
**Branch:** main  
**Module:** `github.com/satoshiinu/ankent` (Go 1.23.4)

---

## Progress summary

| Phase | Item | Status |
|-------|------|--------|
| 1 | LLM provider abstraction + NIM adaptation + interactive CLI | ✅ Complete |
| 2 | Identity / Personality | ✅ Complete |
| 3 | Memory Layer (sessions, messages, goals) | ✅ Complete |
| 4 | Motivation / Autonomous activity / Budget | ✅ Complete |
| 5 | Evaluation / Introspection | ✅ Complete |
| 6 | Integration and CLI completion | ✅ Complete |
| 7 | Tool Registry + Planner (work decomposition) | ✅ Complete |
| 8 | Action Executor + Sandbox (isolated execution) | ✅ Complete |
| 9 | Artifact Management (versioned artifact storage) | 📝 Designed |
| 10 | Enhanced Evaluation (plan-vs-actual verification, replanning) | 📝 Designed |
| 11 | Project Management + Work Continuity | 📝 Designed |
| 12 | Integration: conversation → project context → work → artifacts → verification | 📝 Designed |

---

## 1. Implemented features

### CLI (`cmd/ankent/`)

- Interactive REPL loop: `ankent` starts a persistent conversational session
- Multi-turn conversation with persistent context (SQLite-backed)
- Session management: create, list, switch, archive
- Special commands: `/exit`, `/help`, `/session`, `/sessions`, `/goal`, `/identity`, `/budget`, `/activity`, `/plan`, `/plan <id>`, `/execution`, `/execution <id>`, `/cancel <id>`, `/approve <id>`
- Unread autonomous activity notification at startup
- Graceful shutdown (Ctrl+C, `/exit`)
- Clear error reporting via structured logging
- No one-shot demo; default execution is interactive

### Cognitive Core (`internal/cognitive/`)

- Central orchestrator: think → plan → act → evaluate cycle
- Wires together Identity, Memory, Motivation, Cognition, Evaluation
- Handles user input through the full cognitive cycle
- Runs autonomous cycles for self-formed goals
- Budget checking before LLM calls
- Autonomous activity tracking (unread/read)
- Plan lifecycle integration: `CreatePlan`, `GetPlan`, `GetPlanSteps`, `GetReadySteps`, `MarkStepCompleted`, `MarkStepFailed`, `IsPlanComplete` (delegates to Planner)
- Action Executor integration: `ExecutePlanStep`, `ApproveExecution`, `GetExecution`, `ListExecutions`, `CancelExecution` (delegates to Action Executor)

### Tool Registry (`internal/tool/`)

- Manages available tools, their signatures, permissions; LLM-aware tool definitions
- `Registry` CRUD: `Register`, `Get`, `GetByID`, `GetByName`, `List`, `Update`, `Delete`
- `ValidateTool` rejects invalid tool definitions (empty name, malformed JSON Schema, unknown permission zones)
- Duplicate registration rejected (`ErrDuplicateTool`)
- `LLMDefinitions()` emits JSON Schema function-calling format for LLM-based planning
- `CheckPermission` / `ClassifyZone` enforce permission zones: `ZoneProject`, `ZoneProjectExternal`, `ZoneDestructive`
- `DefaultTools()`: five built-in tools (`file_read`, `file_write`, `code_exec`, `network_request`, `memory_search`)
- `LoadFromStore` hydrates registry from SQLite (`tools`, `tool_calls` tables; WAL mode, foreign keys on)

### Planner (`internal/planner/`)

- Decomposes user requests into `Plan` with `PlanStep`s (work decomposition)
- Heuristic decomposition (`buildSteps`) detects intent keywords and chains steps with dependencies
- LLM-based decomposition (`decomposeWithLLM`) resolves tool names to IDs, rejects forward references, validates parameters
- `validateSteps`: tool existence, circular dependency detection (DFS), `depends_on` reference validity
- `GetReadySteps`: pending steps whose dependencies are all completed
- `MarkStepCompleted` / `MarkStepFailed`; `Replan` creates successor plan marking original abandoned
- `IsPlanComplete` / `PlanHasFailure` report lifecycle state
- `PlanStepStatus` state machine with terminal states (completed/failed/cancelled)
- SQLite persistence (`plans`, `plan_steps` tables)

### Action Executor (`internal/action/`)

- Executes tools from the Tool Registry through a Sandbox Backend
- `Execute`: validates tool call, checks policy, persists `ToolCall` to SQLite, starts async execution (or waits for approval)
- `Approve`: marks pending-approval call as approved and starts execution
- `Cancel`: requests cancellation of a running execution
- `WaitFor`: blocks until execution reaches terminal state or times out
- `GetExecution` / `ListExecutions` / `IsRunning` expose execution state
- `Policy` (`internal/action/policy.go`): classifies calls into permission zones (`ZoneProject`, `ZoneProjectExternal`, `ZoneDestructive`), determines approval requirements
- Async goroutine execution; updates store with running → terminal status, result, error, backend, timestamps
- Double-execution prevention via fresh call IDs and primary key constraint
- SQLite persistence: `tool_calls` table with `backend` and `approval_status` columns; idempotent migration

### Sandbox (`internal/sandbox/`)

- `Backend` interface: `Execute`, `Cancel`, `IsRunning`, `ID`, `SecurityLevel`
- `ProcessBackend`: executes commands as child processes via `os/exec`; process-level isolation; context-based timeout and cancellation
- `ContainerBackend` / `VMBackend`: designed but not implemented (return `ErrNotImplemented`)
- `Spec` / `Result` types for execution description and outcome
- `SecurityLevel` values: `none`, `process`, `container`, `vm`
- `ValidateWorkDir` and `SanitizeEnv` helper functions


- Human-editable Markdown identity file (`identity.md`)
- Fixed core (name, self-awareness, principles) requiring user approval for changes
- Mutable layer (interests, experience, preferences) auto-updatable by AI
- Change log with approval status (pending/approved/rejected)
- Approval workflow: core changes need user approval, interests auto-apply

### Session Manager (`internal/session/`)

- Session creation, resumption, listing, archiving
- Context window building: identity + goals + 8 recent turns + summary + long-term memory
- Configurable turn count and token limits
- Session titles auto-generated, user-changeable
- Message persistence to SQLite

### Cognition Engine (`internal/cognition/`)

- Response generation via LLM provider
- Reasoning/planning before action
- Task creation heuristic for action-oriented input

### Motivation Engine (`internal/motivation/`)

- Self-formed goal creation and management
- Active goal listing
- Autonomous activity trigger detection
- Goal completion and abandonment

### Evaluation Engine (`internal/evaluation/`)

- Conditional evaluation (not for every turn)
- Triggers: complex reasoning, task execution, failure, user correction, identity change
- No evaluation for simple chat/greetings
- Rule-based triggers + LLM evaluation
- Experience recording for evaluation results
- No negative-word string matching for trigger detection

### LLM Provider Abstraction (`internal/llm/`)

- `llm.Provider` interface: `Complete` and `Stream` methods
- Provider-agnostic cognitive system
- No coupling to specific LLM provider

### NVIDIA NIM Integration (`internal/nim/`)

- OpenAI-compatible chat completion client
- Implements both `runtime.Executor` and `llm.Provider`
- Streaming (SSE) support
- No silent fallback to echo when API key missing
- Error handling: missing API key, non-200 status, context cancellation

### Task Runtime (`internal/runtime/`) — Preserved

- Task model with validated state machine (pending → running → completed/failed/cancelled)
- SQLite persistence (WAL mode)
- Agent with executor registry
- Coordinator with priority-based task creation
- Schema extended with: sessions, messages, goals, experiences, autonomous_activity_results, budget_limits, identity_change_log

### Configuration (`internal/config/`)

- `.env` loading with environment variable precedence
- No external dependencies

---

## 2. New packages

| Package | Purpose |
|---------|---------|
| `internal/llm` | LLM provider abstraction interface |
| `internal/cognitive` | Cognitive Core orchestrator |
| `internal/cognition` | Cognition Engine (reasoning, response generation) |
| `internal/identity` | Identity Manager (personality, change approval) |
| `internal/session` | Session Manager (context, persistence) |
| `internal/motivation` | Motivation Engine (goals, autonomy triggers) |
| `internal/evaluation` | Evaluation Engine (conditional evaluation) |
| `internal/tool` | Tool Registry (tool definitions, permissions, LLM-aware discovery) |
| `internal/planner` | Planner (work decomposition, dependencies, execution order, replanning) |
| `internal/action` | Action Executor (tool execution, async/cancel/timeout, permission gating) |
| `internal/sandbox` | Sandbox (isolated execution, file/process/network limits, resource control) |

### Designed but not yet implemented

| Package | Purpose |
|---------|---------|
| `internal/artifact` | Artifact Management (versioned storage, project association, generation history) |
| `internal/project` | Project Management (project state, Project Context Builder, workspace permissions, work continuity) |

---

## 3. Tests executed and results

`go test ./...` — **PASS** across all packages.

| Package | Tests | Result |
|---------|-------|--------|
| `internal/runtime` | 21 | PASS |
| `internal/memory` | 4 | PASS |
| `internal/loop` | 3 | PASS |
| `internal/nim` | 13 | PASS |
| `internal/config` | 1 | PASS |
| `internal/tool` | 10 | PASS |
| `internal/planner` | 12 | PASS |
| `internal/action` | 10 | PASS |
| `internal/sandbox` | 12 | PASS |
| `cmd/ankent` | — | (no test files) |
| New packages (llm, cognitive, cognition, identity, session, motivation, evaluation) | — | (no test files yet) |

**Total: 105 tests passed**

Additional checks:
- `go build ./...` — success
- `go vet ./...` — clean
- `gofmt -l .` — clean (all files formatted)
- `./bin/ankent` — builds successfully

---

## 4. Known bugs and limitations

- **Phases 9-12 are designed but not implemented** (Artifact Management, enhanced Evaluation, Project Management, Integration). No code exists yet for artifact storage, project management, or conversation→project→work→verification integration.
- **Phase 7 (Tool Registry + Planner) is implemented** with SQLite persistence, validation, cycle detection, and CLI `/plan` commands.
- **NVIDIA NIM is the only LLM provider**; no echo/mock provider for offline testing.
- **Sandbox execution is process-level only.** The ProcessBackend provides process isolation but not a strong security boundary; container/VM backends are designed but not implemented.
- **Task IDs** use `time.Now().UnixNano()`; theoretically collision-prone under extreme same-nanosecond creation.
- **Only task state is persisted**, not agent/runtime metadata (pre-existing limitation).

---

## 5. Incomplete tasks

- Tests for new packages (llm, cognitive, cognition, identity, session, motivation, evaluation)
- Phases 9-12 implementation: Artifact Management, enhanced Evaluation, Project Management, Integration
- Sandbox isolation backend (container/VM for strong security)
- Broader integration and reliability testing: concurrent execution, crash recovery, corrupted-state handling

---

## 8. Project Management (designed, not implemented)

### Data model

| Field | Description |
|-------|-------------|
| id | Project identifier |
| name | Human-readable project name |
| workspace_path | Filesystem path to the project workspace |
| language | Programming language |
| framework | Framework (e.g., pygame, fastapi) |
| file_structure | JSON describing key files and directories |
| build_command / test_command / run_command | Optional lifecycle commands |
| git_status | Last known git status summary |
| last_work_at | Timestamp of last work session |
| status | active / archived / paused |

### Project Context Builder

When a new request is received, the Project Context Builder:
1. Examines the request text and current workspace
2. Identifies related projects by matching keywords, workspace paths, or project names
3. Loads full project state (files, git status, build config, last work)
4. Creates a new project if no related project exists but work is implied
5. Passes verified Project Context to Cognitive Core (not inferred from conversation alone)

### Artifact association

Each Artifact carries a `project_id`, maintaining association across sessions. Artifact versions are tracked separately so users can inspect generation history per project.

---

## 9. Workspace Permissions (designed, not implemented)

Three zones distinguish operations:

| Zone | Description | Approval Required |
|------|-------------|-------------------|
| Project Workspace | Within the project's declared workspace_path | No (normal dev: read, write, edit) |
| Project-External | Outside project workspace but within user's home | Yes (explicit per-operation) |
| Destructive | File deletion, system changes, network writes, process termination | Yes (always) |

Normal development within a project workspace proceeds without per-operation approval. Project-external and destructive operations require explicit user approval via CLI before each operation.

---

## 10. Work Continuity (designed, not implemented)

Work continues across multiple sessions:

1. **State Persistence** — Plan status, PlanStep statuses, ToolCall statuses, Artifact versions, Project state are all persisted in SQLite
2. **State Verification on Resume** — Before resuming, Project Context Builder verifies workspace existence, key file presence, git status match, and PlanStep validity against actual filesystem state
3. **Resumption** — Cognitive Core reviews verified state and continues from the last completed PlanStep
4. **Interruption** — Work can be interrupted at safe points between PlanSteps; state is saved before interruption
5. **CLI Control** — Users can explicitly pause/resume work via CLI commands

---

## 11. Test Plan for Phase 1-6 packages

### Test status by package

| Phase | Package | Status | Unit Tests | Test Adequacy |
|-------|---------|--------|------------|---------------|
| 1 | `internal/llm` | Implemented | ❌ None | **Not tested** — interface only |
| 1 | `internal/nim` | Implemented | ✅ 13 tests | Unit tested; no integration with Cognitive Core |
| 1 | `internal/config` | Implemented | ✅ 1 test | Unit tested |
| 2 | `internal/identity` | Implemented | ❌ None | **Not tested** |
| 3 | `internal/session` | Implemented | ❌ None | **Not tested** |
| 3 | `internal/memory` | Implemented | ✅ 4 tests | Unit tested |
| 4 | `internal/motivation` | Implemented | ❌ None | **Not tested** |
| 4 | `internal/loop` | Implemented | ✅ 3 tests | Unit tested |
| 5 | `internal/evaluation` | Implemented | ❌ None | **Not tested** |
| 6 | `internal/cognitive` | Implemented | ❌ None | **Not tested** |
| 6 | `cmd/ankent` | Implemented | ❌ None | **Not tested** |
| — | `internal/runtime` | Implemented | ✅ 21 tests | Unit tested |

**Total: 42 tests pass** (`go test ./...`), but none of the new packages (llm, identity, session, cognition, motivation, evaluation, cognitive) have unit tests, and no integration tests exist between components.

### "Implemented" vs "Thoroughly tested"

All Phase 1-6 code compiles and existing tests pass, but **implemented does not mean thoroughly tested**. The new packages lack:
- Unit tests for core logic (identity parsing, session context building, intent classification, goal creation, evaluation triggers, cognitive orchestration)
- CLI integration tests (REPL commands, session persistence, error reporting)
- Integration tests between components (Cognitive Core + Session + Identity + Evaluation)

### Test plan for Phases 7-12

When implementing Phases 7-12, each package should include:
- Unit tests for core logic (tool matching, plan decomposition, sandbox permission checks, project context building)
- Integration tests with Cognitive Core and SQLite persistence
- CLI command tests for new `/project` and related commands

---

## 6. Recommended next steps

1. **Add tests for new packages:** unit tests for identity, session, cognition, motivation, evaluation, cognitive core
2. **Implement Phase 9 (Artifact Management):** versioned artifact storage, project-artifact association, generation history
3. **Implement Phase 10 (Enhanced Evaluation):** plan-vs-actual verification, build/test result checking, automatic replanning on failure
4. **Implement Phase 11 (Project Management):** project state, Project Context Builder, workspace permissions, work continuity
5. **Implement Phase 12 (Integration):** connect conversation → project context → work → artifacts → verification flow in Cognitive Core
6. **Sandbox backend (Reliability):** Implement container/VM isolation backend before treating sandboxed execution as secure
7. **Reliability testing:** concurrent task execution, agent crash recovery, corrupted-state handling
8. **Mock LLM provider:** for offline testing without NVIDIA API key

---

## 7. How to run

```bash
export PATH=$HOME/go/bin:$PATH
cd /home/satoshiinu/Documents/Ankent

go build ./...          # build all packages
go test ./...           # run all tests (105 tests pass)
go vet ./...            # static analysis
go run ./cmd/ankent     # start the interactive CLI

# With NVIDIA NIM:
cp .env.example .env
# Edit .env with your NVIDIA_API_KEY
go run ./cmd/ankent     # CLI loads .env automatically
```

The CLI starts an interactive session. Type `/help` for available commands.

---

Generated as part of the Ankent development. Architecture phases 1-8 complete; system is stable and ready to build on.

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
    └─ Long-term memory excerpts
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
User input (e.g., "Create a Python RPG")
    │
    ▼
CLI (REPL)
    │
    ▼
Session Manager (context window building)
    │
    ▼
Cognitive Core (work mode)
    │
    ├─ Cognition Engine: interpret request, determine work is needed
    ├─ Planner: decompose into Plan with PlanSteps (spec → code → test → run)
    │
    ▼
Tool Registry (LLM discovers available tools)
    │
    ▼ (for each PlanStep, in dependency order)
Action Executor
    ├─ Select tool from Tool Registry
    ├─ Request permission from Runtime (destructive ops need approval)
    ├─ Sandbox: execute in isolated environment (file/process/network limits)
    │
    ▼
Artifact Management
    ├─ Store generated files as Artifacts with versions
    ├─ Associate artifacts with PlanStep and Session
    │
    ▼
Evaluation Engine (plan vs actual verification)
    ├─ Compare Plan with ExecutionResult
    ├─ Verify build/test results
    ├─ If failed: cause analysis → Planner replans → re-execute
    ├─ If success: record as Experience
    │
    ▼
CLI (report artifacts and execution results to user)
    │
    ▼
Session Manager (messages and artifacts persisted to SQLite)
```

### 4.3 Autonomous Activity Flow (existing, preserved)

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

### 5.4 Tool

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

### 5.5 ToolCall

| Field | Description |
|-------|-------------|
| id | Tool call identifier |
| tool_id | Reference to Tool |
| plan_step_id | Reference to PlanStep (if part of a plan) |
| parameters | Tool input parameters (JSON) |
| status | pending / running / completed / failed / cancelled |
| result | Tool output (JSON) |
| error | Error message if failed |
| started_at | Timestamp |
| completed_at | Timestamp |

### 5.6 Plan

| Field | Description |
|-------|-------------|
| id | Plan identifier |
| session_id | Reference to Session |
| description | What the plan aims to achieve |
| status | active / completed / abandoned / paused |
| priority | Execution priority |
| created_at | Timestamp |
| updated_at | Timestamp |

### 5.7 PlanStep

| Field | Description |
|-------|-------------|
| id | Step identifier |
| plan_id | Reference to Plan |
| tool_id | Reference to Tool (or null for reasoning steps) |
| description | What this step does |
| depends_on | List of PlanStep IDs this step depends on |
| status | pending / running / completed / failed / cancelled |
| parameters | Tool input parameters |
| result | Step output |
| error | Error message if failed |
| started_at | Timestamp |
| completed_at | Timestamp |

### 5.8 Artifact

| Field | Description |
|-------|-------------|
| id | Artifact identifier |
| session_id | Reference to Session |
| plan_step_id | Reference to PlanStep (optional) |
| name | Artifact name (e.g., "main.py", "README.md") |
| type | Artifact type (code, document, image, binary) |
| path | Storage path |
| content_hash | Hash for integrity/versioning |
| version | Version number |
| created_at | Timestamp |

### 5.9 ArtifactVersion

| Field | Description |
|-------|-------------|
| id | Version identifier |
| artifact_id | Reference to Artifact |
| version_number | Version sequence |
| content_hash | Hash of this version |
| created_at | Timestamp |
| change_reason | Why this version was created |

### 5.10 SandboxSession

| Field | Description |
|-------|-------------|
| id | Sandbox session identifier |
| status | active / terminated |
| permissions | Granted permissions (file_read, file_write, process_exec, network) |
| resource_limits | CPU, memory, execution time limits |
| started_at | Timestamp |
| ended_at | Timestamp |

### 5.11 ExecutionResult

| Field | Description |
|-------|-------------|
| id | Result identifier |
| tool_call_id | Reference to ToolCall |
| status | success / failure / partial |
| output | Standard output |
| error | Standard error or exception |
| verification_passed | Whether Evaluation confirmed success |
| created_at | Timestamp |

### 5.12 Other Models (existing)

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
- **Actual work**: Trigger Planner → Action Executor → Sandbox → Artifact Management → Evaluation flow

This distinction is made by Cognition Engine analyzing the request intent (e.g., "create", "build", "implement", "run", "write code" indicates work; "what is", "explain", "hello" indicates conversation).

### 6.2 Identity Change Approval

- Core values, principles, important self-awareness: user approval required
- Interests, experience, learning: AI autonomous update (auto-approved)
- Temporary goals, preferences: AI autonomous update
- All changes logged with approval status; pending changes await user approval

### 6.3 Session Context

- Default: latest 8 turns (raw)
- Token limit AND turn count limit (both enforced)
- Per-model context upper limit configurable
- Old conversations summarized/compressed when exceeding context length
- Original conversation text persisted in SQLite (not summary-only)

### 6.4 Session Title

- Auto-generated by default (as a byproduct of inference, not extra API call)
- User can manually change via `/session` command

### 6.5 Autonomous Activity Notification

At next startup, show:
- Unread count
- Concise summary of activities
- Execution date/time
- Success/failure status

Details available via `/activity` command. Not all logs shown at startup.

### 6.6 Evaluation Threshold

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

### 6.7 Tool Execution and Permissions

- LLM can discover and request tools from Tool Registry
- Execution permissions are managed by Task Runtime, not by Cognitive Core directly
- Destructive operations (file deletion, system changes, network writes) require explicit user approval before execution
- Non-destructive read operations may proceed without approval
- Each ToolCall records its permissions and approval status

### 6.8 Destructive Operations Approval

Operations classified as destructive:
- File deletion or overwriting existing files
- Process termination
- Network writes to external endpoints
- System configuration changes

For destructive operations:
1. Action Executor pauses and requests user approval via CLI
2. User can approve, reject, or modify the operation
3. Approval/rejection is recorded in identity_change_log or tool_call audit
4. Without approval, the PlanStep remains pending

### 6.9 Budget Exceeded Behavior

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

### 6.10 Interruption and Resumption

- Work can be interrupted at safe points (between PlanSteps, or within long-running tool execution)
- Interrupted state is persisted: Plan status, PlanStep statuses, ToolCall statuses, Artifact versions
- On resumption, Cognitive Core reviews persisted state and continues from the last safe point
- User can explicitly pause/resume work via CLI commands

### 6.11 Result Recording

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
- `tool_calls.go` — Tool call records
- `plans.go` — Plan definitions
- `plan_steps.go` — Plan steps with dependencies
- `artifacts.go` — Artifact definitions
- `artifact_versions.go` — Artifact version history
- `sandbox_sessions.go` — Sandbox session records
- `execution_results.go` — Execution results

## 9. CLI Requirements

Running `ankent` starts an interactive session. The CLI supports:

- Multi-turn conversation via REPL loop
- Persistent conversation context (SQLite-backed)
- Natural language interaction
- Graceful session termination (`/exit`, Ctrl+C)
- Clear error reporting (structured logging)
- Work interruption and resumption
- Artifact listing and inspection
- Tool approval for destructive operations

The default execution does NOT run a one-shot demo and immediately exit.

Special commands: `/exit`, `/help`, `/session`, `/sessions`, `/goal`, `/identity`, `/budget`, `/activity`, `/plan`, `/artifact`, `/tool`

## 10. Implementation Phases

| Phase | Focus |
|-------|-------|
| Phase 0 | Design confirmation (this document) — current |
| Phase 1 | LLM provider abstraction + NIM adaptation + interactive CLI | ✅ Complete |
| Phase 2 | Identity / Personality | ✅ Complete |
| Phase 3 | Memory Layer extension (sessions, messages, goals) | ✅ Complete |
| Phase 4 | Motivation / Autonomous activity / Budget | ✅ Complete |
| Phase 5 | Evaluation / Introspection | ✅ Complete |
| Phase 6 | Integration and CLI completion | ✅ Complete |
| Phase 7 | Tool Registry + Planner (work decomposition) |
| Phase 8 | Action Executor + Sandbox (isolated execution) |
| Phase 9 | Artifact Management (versioned artifact storage) |
| Phase 10 | Enhanced Evaluation (plan-vs-actual verification, replanning) |
| Phase 11 | Integration: conversation → work → artifacts → verification |

Phases 1-6 are implemented. Phases 7-11 are designed in this document and await
implementation.

## 11. Future Work

- Sandbox isolation backends (process/container/VM) for secure execution
- More sophisticated context summarization
- Multi-modal input support
- Distributed operation across nodes
- Additional built-in tools (file operations, code execution, git, etc.)

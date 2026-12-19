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

## 3. Components

| Component | Package | Responsibility |
|-----------|---------|---------------|
| **CLI** | `cmd/ankent` | Interactive conversational interface, REPL loop, command handling |
| **Session Manager** | `internal/session` | Session creation/resumption, context window building, message persistence |
| **Cognitive Core** | `internal/cognitive` | Central orchestrator: think → plan → act → evaluate cycle |
| **Cognition Engine** | `internal/cognition` | Input interpretation, reasoning, response generation |
| **Identity Manager** | `internal/identity` | Identity/personality management, change approval flow |
| **Memory Manager** | `internal/memory` | Versioned Markdown knowledge/experience store |
| **Motivation Engine** | `internal/motivation` | Interests, curiosity, self-formed goals, autonomy triggers |
| **Evaluation Engine** | `internal/evaluation` | Conditional evaluation: accuracy, usefulness, consistency, gap analysis |
| **LLM Provider** | `internal/llm` | Inference backend abstraction (interface) |
| **NVIDIA NIM Client** | `internal/nim` | OpenAI-compatible chat client implementing `runtime.Executor` and `llm.Provider` |
| **Task Runtime** | `internal/runtime` | Task model, state machine, SQLite store, agent, coordinator (existing, preserved) |
| **Coordinator** | `internal/runtime` | Task creation, priority scheduling, agent assignment (existing, redefined) |

## 4. Data Flow

### 4.1 Conversation Flow (user input trigger)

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
    ├─ Identity Manager (tone, constraints)
    ├─ Memory Manager (past conversations, long-term memory)
    ├─ Motivation Engine (related goals, interests)
    │
    ▼
Cognition Engine (reasoning, response generation)
    │
    ├─ LLM Provider (NVIDIA NIM)
    │
    ▼
Evaluation Engine (conditional: complex reasoning, task execution, failure,
                     user correction, identity change proposal)
    │
    ├─ Memory Manager (evaluation result saved as experience)
    │
    ▼
CLI (response displayed to user)
    │
    ▼
Session Manager (messages persisted to SQLite)
```

### 4.2 Autonomous Activity Flow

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

### 5.4 Other Models

- **Message**: role, content, timestamp, metadata (JSON)
- **Goal**: description, status, priority, source (curiosity/issue/user_request)
- **Experience**: type, summary, rationale, result, learning, scores
- **AutonomousActivityResult**: trigger_type, summary, status (unread/read)
- **BudgetLimit**: scope, metric, limit_value, current_value, reset_at
- **Task** (existing): id, type, status, priority, payload, result, error

## 6. Policies

### 6.1 Identity Change Approval

- Core values, principles, important self-awareness: user approval required
- Interests, experience, learning: AI autonomous update (auto-approved)
- Temporary goals, preferences: AI autonomous update
- All changes logged with approval status; pending changes await user approval

### 6.2 Session Context

- Default: latest 8 turns (raw)
- Token limit AND turn count limit (both enforced)
- Per-model context upper limit configurable
- Old conversations summarized/compressed when exceeding context length
- Original conversation text persisted in SQLite (not summary-only)

### 6.3 Session Title

- Auto-generated by default (as a byproduct of inference, not extra API call)
- User can manually change via `/session` command

### 6.4 Autonomous Activity Notification

At next startup, show:
- Unread count
- Concise summary of activities
- Execution date/time
- Success/failure status

Details available via `/activity` command. Not all logs shown at startup.

### 6.5 Evaluation Threshold

Evaluation is conditionally triggered, not for every turn:

**Evaluation targets:**
- Complex reasoning/planning completion
- Task/tool execution
- Failures or unexpected results
- User corrections or clear feedback
- Important identity change proposals

**Not evaluated:** Simple chat or greetings

**Method:** Rule-based triggers + LLM evaluation combined. No simple negative-word
string matching for determining evaluation targets.

### 6.6 Budget Exceeded Behavior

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
| `NVIDIA_API_KEY` | NVIDIA NIM API key (required) | (none) |
| `NVIDIA_BASE_URL` | NIM API base URL | `https://integrate.api.nvidia.com/v1` |
| `NVIDIA_MODEL` | Model name | (none) |
| `NVIDIA_TIMEOUT` | HTTP request timeout | `300s` |
| `NVIDIA_STREAM` | Enable streaming (SSE) | `false` |
| `NVIDIA_MAX_TOKENS` | Maximum tokens in response | (none) |

Budget configuration is stored in SQLite (`budget_limits` table) with defaults:
- cycle/api_calls: 50, cycle/tokens: 100000, cycle/execution_seconds: 300
- day/api_calls: 500, day/tokens: 1000000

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

## 9. CLI Requirements

Running `ankent` starts an interactive session. The CLI supports:

- Multi-turn conversation via REPL loop
- Persistent conversation context (SQLite-backed)
- Natural language interaction
- Graceful session termination (`/exit`, Ctrl+C)
- Clear error reporting (structured logging)

The default execution does NOT run a one-shot demo and immediately exit.

Special commands: `/exit`, `/help`, `/session`, `/sessions`, `/goal`, `/identity`, `/budget`, `/activity`

## 10. Implementation Phases

| Phase | Focus |
|-------|-------|
| Phase 0 | Design confirmation (this document) |
| Phase 1 | LLM provider abstraction + NIM adaptation + interactive CLI |
| Phase 2 | Identity / Personality |
| Phase 3 | Memory Layer extension (sessions, messages, goals) |
| Phase 4 | Motivation / Autonomous activity / Budget |
| Phase 5 | Evaluation / Introspection |
| Phase 6 | Integration and CLI completion |

Phases 1-6 are implemented in this change. Documentation is synchronized with
implementation.

## 11. Future Work

- Sandbox isolation backends for secure execution
- More sophisticated context summarization
- Multi-modal input support
- Distributed operation across nodes

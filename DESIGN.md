# Ankent Design

> Discover. Think. Plan. Execute. Evolve.

This document describes the architecture of Ankent, a distributed autonomous
multi-agent system. It is kept in sync with the implementation.

## 1. Overview

Ankent continuously discovers opportunities, establishes goals, plans tasks,
executes them, evaluates outcomes, and improves through accumulated experience.

The initial implementation focuses on a **local runtime** before any
distributed infrastructure is added (see AGENTS.md section 8).

## 2. Components

| Component | Responsibility |
|-----------|----------------|
| **Runtime** | Owns the persistent store, tracks registered agents, drives task execution from pending to terminal state. |
| **Store** | SQLite persistence for tasks so state survives process restarts. |
| **Coordinator** | Creates tasks and hands them to the runtime. Does not execute tasks. |
| **Agent** | Persistent worker that picks up and executes tasks via registered executors. |
| **Executor** | Performs the actual work of a single task type. Returns a result or error. |
| **Task** | Unit of work: id, type, status, payload, result, error, timestamps. |

## 3. Task Lifecycle

A task progresses through these statuses:

```
pending  ->  running  ->  completed
   \->  cancelled
   \->  failed
running  ->  completed
   ->  failed
   ->  cancelled
```

- **pending**: created, not yet picked up.
- **running**: an agent is executing the task.
- **completed**: finished successfully, result stored.
- **failed**: execution failed, error stored.
- **cancelled**: cancelled before completion.

`pending -> running -> completed/failed` is the normal execution path.
`pending -> failed` is used when a task cannot be executed (e.g. no executor
registered for its type). Terminal states (`completed`, `failed`, `cancelled`)
have no outgoing transitions.

Each task carries a `priority` integer (higher = more urgent). Pending tasks
are listed and dispatched in priority order, so higher priority work is picked
up first.

Transitions are validated by `Task.Transition`. Persistence is handled by
`Store.Update`; each persisted state is a valid state.

## 4. Runtime

The `Runtime` ties the store, agents, and coordinator together:

- `RegisterAgent(agent)`: registers an agent so it can receive tasks.
- `RunTask(ctx, task)`: executes a single pending task using the best-fit
  registered agent, persisting after each transition.
- `ListPending()`: returns all pending tasks ordered by priority (higher first),
  then creation time.

When no agent can execute a task type, the task is transitioned to `failed`
with an explanatory error and persisted.

## 5. Storage

Tasks are stored in SQLite (WAL mode) at a configurable path. Schema:

```sql
CREATE TABLE tasks (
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
CREATE INDEX idx_tasks_status ON tasks(status);
CREATE INDEX idx_tasks_priority ON tasks(priority DESC, created_at);
```

Timestamps are stored as RFC3339Nano. Tasks survive process restarts; reopening
the store recovers the last persisted state of every task.

## 6. Agent Execution

An `Agent` holds a map of task type -> `Executor`. `Agent.Run(ctx, task)`:

1. Requires the task to be `pending`; transitions it to `running`.
2. Looks up the executor for the task type.
3. Executes the executor.
4. On success: transitions to `completed`, stores the result.
5. On executor error: transitions to `failed`, stores the error message.
6. On context cancellation: returns `ctx.Err()` without marking the task failed,
   leaving it `running` so it can be recovered/reclaimed.

Executors must be safe for concurrent use and must not mutate persistent state
directly; the runtime persists results.

## 7. Sandbox

Agent execution runs through the `Executor` interface. The sandbox backend
(process / container / VM) is planned but not yet implemented. Execution must
**not** be treated as secure until an isolation backend is implemented and
tested (see AGENTS.md section 6 and the Reliability Requirements).

## 8. Concurrency

- `Agent` guards its executor registry with a `sync.RWMutex`.
- `Runtime` guards its agent registry with a `sync.RWMutex`.
- The SQLite store uses WAL mode for concurrent readers and serialized writers.

## 9. Memory System

The Memory System stores Markdown knowledge and experience as versioned files
on the filesystem (AGENTS.md section 5). Each record is a `.md` file alongside
a `.version` sidecar holding a monotonic version number.

- **Atomic writes**: content is written to a temp file in the same directory,
  then renamed into place, so a crash never leaves a torn record.
- **File-level write locking**: each record id has its own `sync.RWMutex`; reads
  take a read lock, writes take a write lock, allowing concurrent readers and
  serialized writers per file.
- **Version tracking**: every `Write` bumps the record's version, providing
  change history and rollback points.
- **Operations**: `Read`, `Write`, `Delete`, `List`.

## 10. Autonomous Loop

The Autonomous Loop implements the Observe -> Execute -> Evaluate cycle
(AGENTS.md section 4). Each tick lists pending tasks through the runtime and
executes each one, logging outcomes. Context cancellation aborts the current
tick.

- **Observe**: `Runtime.ListPending()` returns pending tasks in priority order.
- **Execute**: `Runtime.RunTask()` runs each task through its registered agent.
- **Evaluate**: outcomes are logged; failed tasks remain persisted for
  inspection and recovery.

- `Tick(ctx)`: a single iteration, useful for tests.
- `Run(ctx)`: repeats on an interval until ctx is cancelled or `Stop()` is called.

## 11. Completion Criteria (Core Runtime Milestone)

1. A Coordinator creates a task. (`Coordinator.CreateTask`)
2. The task is persisted in SQLite. (`Store.Insert`)
3. An Agent receives and executes it. (`Runtime.RunTask` + `Agent.Run`)
4. The result is persisted. (`Store.Update`)
5. The system recovers task state after restarting. (reopen store on same DB)

## 12. Configuration

Configuration is read from environment variables, with optional `.env` file
support so secrets can be kept out of source control. The `internal/config`
package loads `.env` at startup; variables already set in the environment take
precedence over values in `.env`.

| Variable | Purpose | Default |
|----------|---------|---------|
| `ANKENT_DB` | SQLite database path | `./data/ankent.db` |
| `ANKENT_EXECUTOR` | Executor to use: `echo` or `nim` | `echo` |
| `ANKENT_TASK_TYPE` | Task type for the demo task | value of `ANKENT_EXECUTOR` |
| `ANKENT_TASK_PAYLOAD` | Task payload for the demo task | `hello ankent` |
| `NVIDIA_API_KEY` | NVIDIA NIM API key (required for `nim` executor) | *(none)* |
| `NVIDIA_BASE_URL` | NIM API base URL | `https://integrate.api.nvidia.com/v1` |
| `NVIDIA_MODEL` | Model name for chat completions | *(none)* |
| `NVIDIA_TIMEOUT` | HTTP request timeout (Go duration format, e.g. `300s`) | `300s` |
| `NVIDIA_STREAM` | Enable streaming (SSE) responses | `false` |
| `NVIDIA_MAX_TOKENS` | Maximum tokens in model response | *(none)* |

A `.env.example` file is provided as a template; copy it to `.env` and fill in
your values. `.env` is gitignored and must not be committed.

## 13. NVIDIA NIM Integration

The `internal/nim` package implements an OpenAI-compatible chat completion
client for NVIDIA NIM. It implements `runtime.Executor`, so it can be registered
with an `Agent` just like any other executor — the Agent Runtime knows nothing
about NIM.

- **Request**: POST `<base-url>/chat/completions` with a JSON body containing
  `model`, `messages` (single user message from the task payload), `temperature`,
  and optionally `max_tokens` and `stream`. Authenticated with
  `Authorization: Bearer <api-key>`.
- **Response validation**: the response must contain a non-empty `choices`
  array; `choices[0].message.content` must be non-empty. Empty or missing
  content returns an error.
- **Streaming (SSE)**: when `NVIDIA_STREAM=true`, the client uses
  `text/event-stream` and accumulates `delta.content` chunks until `[DONE]`.
  This avoids timeout issues on long non-streaming responses.
- **Error handling**: missing `NVIDIA_API_KEY` returns an error (no silent
  fallback to echo). Non-200 HTTP status codes return the status and body.
  Context cancellation is propagated through `http.NewRequestWithContext`.
- **No API key logging**: the `Authorization` header value is never logged.
- **Timeout**: configurable via `NVIDIA_TIMEOUT` (Go duration, default `300s`).

To use: set `ANKENT_EXECUTOR=nim` and provide `NVIDIA_API_KEY` (and optionally
`NVIDIA_MODEL` / `NVIDIA_BASE_URL` / `NVIDIA_TIMEOUT` / `NVIDIA_STREAM` /
`NVIDIA_MAX_TOKENS`) via environment or `.env`.

## 14. Future Work

- Sandbox isolation backends.
- Multi-agent: Coordinator, Core Agents, Specialist Agents.
- Distribution across nodes.

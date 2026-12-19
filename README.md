# Ankent

> Discover. Think. Plan. Execute. Evolve.

Ankent is a persistent, autonomous, personality-driven AI companion built in Go,
inspired by Muse. It maintains a consistent identity and personality, remembers
conversations and experiences, reasons and makes decisions, develops interests
and forms its own goals, and interacts naturally with users through a CLI
interface.

It is not merely a task execution system or an LLM API wrapper. The task
system, scheduler, and executors are internal capabilities that support the AI's
behavior.

NVIDIA NIM is an inference backend, not the identity or intelligence of Ankent
itself.

## Technology

| Area | Choice |
|------|--------|
| Language | Go 1.23+ |
| LLM | NVIDIA NIM (OpenAI-compatible API) |
| State / Task Database | SQLite (WAL mode) |
| Knowledge / Memory | Versioned Markdown files + SQLite |
| Concurrency | File-level RWMutex locking, atomic writes |

## Project Status

| Phase | Item | Status |
|-------|------|--------|
| 1 | LLM provider abstraction + interactive CLI | ✅ Complete |
| 2 | Identity / Personality | ✅ Complete |
| 3 | Memory Layer (sessions, messages, goals) | ✅ Complete |
| 4 | Motivation / Autonomous activity / Budget | ✅ Complete |
| 5 | Evaluation / Introspection | ✅ Complete |
| 6 | Integration and CLI completion | ✅ Complete |
| 7 | Tool Registry + Planner (work decomposition) | 📝 Designed |
| 8 | Action Executor + Sandbox (isolated execution) | 📝 Designed |
| 9 | Artifact Management (versioned artifact storage) | 📝 Designed |
| 10 | Enhanced Evaluation (plan-vs-actual verification, replanning) | 📝 Designed |
| 11 | Integration: conversation → work → artifacts → verification | 📝 Designed |
| — | Sandbox isolation backends | ⏳ Planned |

See [DESIGN.md](DESIGN.md) for architecture details and [AGENTS.md](AGENTS.md)
for project vision and implementation strategy.

## Quick Start

```bash
# Clone and enter the project
cd /home/satoshiinu/Documents/Ankent

# Build
PATH=$HOME/go/bin:$PATH go build ./...

# Run all tests
PATH=$HOME/go/bin:$PATH go test ./...

# Start the interactive CLI
PATH=$HOME/go/bin:$PATH go run ./cmd/ankent
```

Running `ankent` starts an interactive session. Type your message and press Enter.
Use `/help` to see available commands. Use `/exit` or Ctrl+C to exit gracefully.

### Using NVIDIA NIM

Copy `.env.example` to `.env` and fill in your values:

```bash
cp .env.example .env
# Edit .env with your NVIDIA_API_KEY and optional settings
```

The CLI loads `.env` automatically at startup. NVIDIA NIM is the default and
only inference backend — there is no silent fallback to echo.

Configuration via environment variables:

| Variable | Purpose | Default |
|----------|---------|---------|
| `ANKENT_DB` | SQLite database path | `./data/ankent.db` |
| `ANKENT_IDENTITY_FILE` | Identity Markdown file path | `./identity.md` |
| `ANKENT_SESSION_ID` | Resume a specific session | (none) |
| `ANKENT_SESSION_TITLE` | Title for a new session | (auto-generated) |
| `NVIDIA_API_KEY` | NVIDIA NIM API key (required) | (none) |
| `NVIDIA_BASE_URL` | NIM API base URL | `https://integrate.api.nvidia.com/v1` |
| `NVIDIA_MODEL` | Model name | (none) |
| `NVIDIA_TIMEOUT` | HTTP request timeout | `300s` |
| `NVIDIA_STREAM` | Enable streaming (SSE) | `false` |
| `NVIDIA_MAX_TOKENS` | Maximum tokens in response | (none) |

## Available Commands

| Command | Description |
|---------|-------------|
| `/exit`, `/quit` | Exit the session |
| `/help` | Show available commands |
| `/session` | Show current session info |
| `/session <id>` | Switch to another session |
| `/sessions` | List all sessions |
| `/goal` | List active goals |
| `/goal <text>` | Create a new goal |
| `/identity` | Show current identity |
| `/budget` | Show budget status |
| `/activity` | Show unread autonomous activities |
| `/activity read <id>` | Mark an activity as read |

## Project Structure

```
cmd/ankent/          # Interactive CLI entry point
internal/llm/        # LLM provider abstraction (interface)
internal/nim/        # NVIDIA NIM client + llm.Provider adapter
internal/cognitive/  # Cognitive Core (orchestrator)
internal/cognition/  # Cognition Engine (reasoning, response generation)
internal/identity/   # Identity Manager (personality, change approval)
internal/session/    # Session Manager (context, persistence)
internal/motivation/ # Motivation Engine (goals, autonomy triggers)
internal/evaluation/ # Evaluation Engine (conditional evaluation)
internal/tool/       # Tool Registry (tool definitions, permissions) — designed
internal/planner/    # Planner (work decomposition, dependencies) — designed
internal/action/     # Action Executor (tool execution, async/cancel/timeout) — designed
internal/sandbox/    # Sandbox (isolated execution environment) — designed
internal/artifact/   # Artifact Management (versioned storage) — designed
internal/runtime/    # Task model, state machine, SQLite store, agent, coordinator
internal/memory/     # Versioned Markdown knowledge store
internal/loop/       # Autonomous observe→execute→evaluate loop
internal/config/     # .env and environment variable loading
identity.md          # Human-editable identity file
DESIGN.md            # Architecture documentation
AGENTS.md            # Project vision and implementation strategy
```

## License

GNU GPL v2

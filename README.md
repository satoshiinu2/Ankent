# Ankent

> Discover. Think. Plan. Execute. Evolve.

Ankent is a distributed autonomous multi-agent system built in Go. It
continuously discovers opportunities, establishes goals, plans tasks, executes
them, evaluates outcomes, and improves through accumulated experience.

## Technology

| Area | Choice |
|------|--------|
| Language | Go 1.23+ |
| LLM | NVIDIA NIM (OpenAI-compatible API) |
| State / Task Database | SQLite (WAL mode) |
| Knowledge / Memory | Versioned Markdown files |
| File Storage | Filesystem |
| Concurrency | File-level RWMutex locking, atomic writes |

## Project Status

| Priority | Item | Status |
|----------|------|--------|
| 1 | Core Runtime (task model, state machine, SQLite store, agent, coordinator) | ✅ Complete |
| 2 | Coordinator (task creation with priority, ordered dispatch) | ✅ Complete |
| 3 | NVIDIA NIM Integration | ✅ Complete |
| 4 | Memory System (versioned Markdown store) | ✅ Complete |
| 5 | Autonomous Loop (observe → execute → evaluate) | ✅ Complete |
| 6 | Sandbox isolation backends | ⏳ Planned |
| — | Multi-agent distribution | ⏳ Future work |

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

# Run the demo (echo executor)
PATH=$HOME/go/bin:$PATH go run ./cmd/ankent
```

### Using the NVIDIA NIM executor

Copy `.env.example` to `.env` and fill in your values:

```bash
cp .env.example .env
# Edit .env with your NVIDIA_API_KEY and optional settings
```

Then run with the NIM executor:

```bash
ANKENT_EXECUTOR=nim PATH=$HOME/go/bin:$PATH go run ./cmd/ankent
```

Or with `.env` loaded automatically:

```bash
# The demo loads .env automatically at startup
PATH=$HOME/go/bin:$PATH go run ./cmd/ankent
```

Configuration via environment variables:

| Variable | Purpose | Default |
|----------|---------|---------|
| `ANKENT_EXECUTOR` | `echo` or `nim` | `echo` |
| `NVIDIA_API_KEY` | NVIDIA NIM API key (required for `nim`) | *(none)* |
| `NVIDIA_BASE_URL` | NIM API base URL | `https://integrate.api.nvidia.com/v1` |
| `NVIDIA_MODEL` | Model name | *(none)* |
| `ANKENT_DB` | SQLite database path | `./data/ankent.db` |

## Project Structure

```
cmd/ankent/          # CLI demo entry point
internal/config/     # .env and environment variable loading
internal/nim/        # NVIDIA NIM client (OpenAI-compatible API)
internal/runtime/    # Task model, state machine, SQLite store, agent, coordinator, runtime
internal/memory/     # Versioned Markdown knowledge store
internal/loop/       # Autonomous observe→execute→evaluate loop
DESIGN.md            # Architecture documentation
AGENTS.md            # Project vision and implementation strategy
```

## License

MIT

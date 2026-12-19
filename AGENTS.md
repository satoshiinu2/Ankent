# Ankent

> Discover. Think. Plan. Execute. Evolve.

**Status:** Implementation Ready (Draft)

## 1. Overview

Ankent is a distributed autonomous multi-agent system.

It continuously discovers opportunities, establishes goals, plans tasks, executes them, evaluates outcomes, and improves through accumulated experience.

## 2. Technology

| Area | Choice |
|---|---|
| Main Language | Go |
| LLM | NVIDIA NIM |
| State / Task Database | SQLite |
| Knowledge / Memory | Markdown files |
| File Storage | Filesystem |
| Sandbox | Configurable backend |
| Version History | Git-like revision system |

## 3. Architecture

### Agent Management

Hierarchical management:

- **Coordinator:** Manages global goals, priorities, and resources.
- **Core Agents:** Persistent agents that continuously observe and make decisions.
- **Specialist Agents:** Dynamically created agents for specific tasks.

### Runtime

Responsible for:
- Agent lifecycle
- Task execution
- State management
- Scheduling
- Resource management

### Communication

Hybrid communication model:

- Messaging for agent-to-agent communication.
- Shared storage for persistent state, knowledge, and artifacts.

The initial implementation may use local communication, while keeping distributed communication possible.

## 4. Main Loop

Observe → Think → Discover → Plan → Schedule → Execute → Evaluate → Learn and Adapt → Repeat

Thinking is triggered periodically or by relevant events.

## 5. Storage

### SQLite

Stores:
- Tasks
- Agent states
- Schedules
- Execution history
- Memory revision metadata

### Filesystem

Stores:
- Markdown knowledge and experiences
- Agent configurations
- Generated artifacts
- Agent workspaces

### Memory Management

- File-level write locking.
- Atomic file writes.
- Version tracking.
- Change history and rollback.
- Git-like revision and diff capabilities.

Concurrent changes should be evaluated before being merged into shared knowledge.

## 6. Sandbox

Sandbox backends are configurable.

Supported backend targets:
- Process
- Container
- Virtual Machine

The backend must be replaceable without changing Agent Runtime.

Sandbox configuration controls:
- CPU and memory limits
- Execution timeout
- Filesystem permissions
- Network access

Different backends do not necessarily provide equivalent security isolation.

## 7. Continuous Evolution

Ankent improves through:
- Accumulating knowledge and experience.
- Evaluating previous decisions.
- Improving planning and execution strategies.
- Discovering new capabilities.
- Experimenting with proposed improvements.

Changes should be measurable, reversible, and permission-controlled.

## 8. Implementation Strategy

Build incrementally:

1. **Core Runtime:** Agent lifecycle, task model, SQLite persistence.
2. **LLM Integration:** NVIDIA NIM and structured reasoning outputs.
3. **Autonomous Loop:** Discovery, planning, scheduling, execution, evaluation.
4. **Memory:** Markdown storage, locking, revisions.
5. **Sandbox:** Configurable execution backends.
6. **Multi-Agent:** Coordinator, Core Agents, Specialist Agents.
7. **Distribution:** Communication and execution across multiple nodes.

Avoid implementing distributed infrastructure before the local runtime works.

## 9. Design Philosophy

Ankent should not merely wait for instructions.

It should independently discover opportunities, establish goals, organize work, execute tasks, and improve through experience.

The system should continue evolving after its initial activation.

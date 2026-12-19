# AGENTS.md

## Project Direction

Ankent aims to become a persistent, autonomous, personality-driven AI inspired by Muse.

It is not merely a task execution system or an LLM API wrapper.

The primary goal is to build an AI that can:

- Maintain a consistent identity and personality.
- Remember conversations, experiences, and accumulated knowledge.
- Reason, reflect, and make decisions.
- Develop interests and form its own goals.
- Proactively explore topics and pursue goals.
- Maintain continuity across sessions and over time.
- Interact naturally with users.

## Product Priorities

The initial primary interface is CLI.

The first user-facing experience should be an interactive conversational AI, not a task execution demonstration.

The task system, scheduler, agents, and executors are internal capabilities that support the AI's behavior.

NVIDIA NIM is an inference backend, not the identity or intelligence of Ankent itself.

## Architecture Principles

Keep these responsibilities conceptually separate:

- Identity and personality
- Memory and knowledge
- Cognition and reasoning
- Motivation and goal formation
- Perception and observation
- Planning and scheduling
- Action and execution
- Evaluation and reflection
- CLI interaction

Do not implement personality solely as a static system prompt.

Persistent identity, memory, goals, and runtime state should have explicit representations.

Avoid coupling the cognitive system directly to a specific LLM provider.

## CLI Requirements

Running `ankent` should start an interactive session.

The CLI should support:

- Multi-turn conversation.
- Persistent conversation context.
- Natural language interaction.
- Graceful session termination.
- Clear error reporting.

The default execution must not run a one-shot demo or milestone test and immediately exit.

Development tests and diagnostic commands should be separate from normal interactive execution.

## Development Rules

- Read DESIGN.md before implementing features.
- Treat DESIGN.md as the source of product requirements.
- Inspect existing code before changing architecture.
- Prefer incremental, testable implementations.
- Preserve existing working functionality.
- Do not introduce unnecessary abstractions.
- Do not claim a feature is implemented without verifying it.
- Keep documentation synchronized with implementation.
- Never commit API keys or secrets.
- Never automatically fall back to Echo in production.
- Validate LLM-generated actions before execution.
- Ensure autonomous activities have configurable resource limits and permissions.

## Implementation Approach

Prioritize delivering a coherent, usable AI experience over adding isolated infrastructure features.

Do not optimize for completing a checklist of components at the expense of the overall product experience.

When architectural decisions are unclear, evaluate them against the goal of building a persistent, autonomous AI companion.

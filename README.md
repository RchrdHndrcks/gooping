# Gooping

Autonomous codebase agent that receives a goal about a repository and works
continuously to achieve it — features, bugs, refactors, tests — leaving PRs
ready for review.

## Overview

Gooping operates in a continuous SNIFF → THINK → ACT loop:

- **SNIFF**: Analyze the codebase structure and detect external changes.
- **THINK**: Plan the next action based on the goal and current state.
- **ACT**: Generate code, verify in a sandbox, commit, push, and create a PR.

Background goroutines monitor CI status and PR lifecycle (merged/closed)
asynchronously, using SQLite as the single source of truth for coordination.

## Architecture

```
cmd/gooping/main.go           ← Entry point

internal/
  agent/                      ← Session lifecycle, recovery, loop detection
  analyzer/                   ← SNIFF: codebase analysis, fingerprinting
  config/                     ← YAML config loading and validation
  edit/                       ← Parse, apply, and safety-check LLM edits
  engine/                     ← Core loop + SQLite single writer
  executor/                   ← ACT: code gen, sandbox verify, commit, push
  fingerprint/                ← File change detection via hashing
  git/                        ← Git CLI wrapper
  githubapi/                  ← GitHub REST API client
  llm/                        ← LLM provider abstraction (OpenAI, Anthropic)
  memory/                     ← SQLite-backed learning storage and pruning
  notifier/                   ← Event notifications (stdout, GitHub comments)
  observer/                   ← CI watcher + PR status watcher
  planner/                    ← THINK: action planning and goal evaluation
  queue/                      ← DB-backed FIFO for fixes and rebases
  sandbox/                    ← Docker-based verification (build, test, lint)
  spec/                       ← Domain types, config structs, spec generator
```

## Prerequisites

- Go 1.25+
- Git
- Docker (optional, for sandbox verification)
- An OpenAI or Anthropic API key

## Installation

```bash
git clone https://github.com/RchrdHndrcks/gooping.git
cd gooping
go build -o gooping ./cmd/gooping
```

## Configuration

Create a `gooping.yaml` file:

```yaml
goal: "Add user authentication to the API"
mode: feature
autonomy: medium

llm:
  provider: openai
  model: gpt-4o
  cheap_model: gpt-4o-mini
  temperature: 0.3
  budget:
    daily_usd: 5.00
    max_per_run: 50.00

git:
  branch_prefix: gooping
  max_pr_size: 500

sandbox:
  enabled: true
  image: golang:1.26-alpine
```

## Usage

```bash
export OPENAI_API_KEY="sk-..."
gooping -config gooping.yaml
```

## License

MIT

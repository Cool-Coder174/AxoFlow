# Contributing to AxoFlow

Thanks for your interest in contributing to AxoFlow.

## Getting started

```bash
git clone https://github.com/axoflow/axoflow.git
cd axoflow
go mod tidy
make build
```

## Development

- **Build**: `make build`
- **Run TUI**: `make tui` or `go run ./cmd/axoflow`
- **Run tests**: `make test`
- **Tidy deps**: `make tidy`

## Project structure

```
cmd/axoflow/           CLI entrypoint and Cobra commands
internal/
  app/                 App initialization
  tui/                 Bubble Tea TUI
  config/              Configuration loading/saving
  db/                  SQLite persistence
  models/              Core data models
  adapters/            Adapter interface and implementations
  repo/                Repository scanner
  planner/             Plan generation
  runs/                Run execution engine
  policy/              Policy enforcement
  skills/              Skill management
  logs/                Event logging and replay
adapters/sdk-typescript/   TypeScript adapter SDK
```

## Guidelines

- Write idiomatic Go
- Keep packages focused and interfaces lean
- Add tests for non-trivial logic
- Use Lip Gloss for all TUI styling
- Follow the existing code patterns
- Keep the TUI snappy — avoid blocking the main thread

## Adding an adapter

1. Create a new file in `internal/adapters/`
2. Implement the `Adapter` interface
3. Register it in `DefaultRegistry()` in `registry.go`
4. Add detection logic in `Detect()` and `Healthcheck()`

## Commit style

Use conventional commits:
- `feat: add new adapter for X`
- `fix: correct scan detection for monorepos`
- `refactor: simplify plan generation`
- `docs: update README`

# Contributing to AxoFlow

Thanks for your interest in contributing to AxoFlow.

## Getting started

```bash
git clone https://github.com/Cool-Coder174/AxoFlow.git
cd AxoFlow
go build ./cmd/axoflow
```

## Development

Direct Go commands are the cross-platform source of truth. Make targets
mirror them for convenience.

- **Build**: `go build ./cmd/axoflow` or `make build`
- **Run**: `go run ./cmd/axoflow` or `make run`
- **Run TUI**: `go run ./cmd/axoflow tui` or `make tui`
- **Test**: `go test ./...` or `make test`
- **Race**: `go test -race ./...` or `make race`
- **Vet**: `go vet ./...` or `make vet`
- **Tidy modules**: `go mod tidy` or `make tidy`

## Project structure

```
cmd/axoflow/                CLI entrypoint (Cobra) — plan, approve,
                            reject, run, doctor, version
internal/
  workflow/                 Authoritative state machine and Runner
                            interface; the single path from user input
                            to child agent spawn
  cursoragent/              Cursor Agent boundary (single process per
                            approved plan, NDJSON stream, cancellation)
  adapters/                 Adapter interface + cursor-agent stub used
                            for detection and health
  planner/                  Deterministic plan generation
  repo/                     Repository scanner and module graph
  db/                       Versioned SQLite migrations
  models/                   Core data types with typed transitions
  tui/                      Bubble Tea TUI
  app/                      App initialization glue
  config/                   Config file (.axoflow/config.json)
  memory/                   Repo memory notes (secondary)
  logs/                     Event log formatting for replay
  skills/                   Prompt template management (secondary)
```

## Architectural invariants

Every change should preserve these invariants:

1. The only path from user input to a child agent spawn is
   `internal/workflow.Service`. CLI commands, the TUI, and any future
   chat router must call the service, never their own scanner/planner/
   runner combinations.
2. A run may start only when the plan's status is `approved`,
   `ApprovedDigest == Digest`, and the git HEAD at execution time
   equals the HEAD captured at approval. Enforcement lives inside
   `Service.Execute`; never bypass it.
3. State transitions go through `PlanStatus.CanTransitionTo` /
   `RunStatus.IsTerminal`. Do not mutate `Status` fields directly from
   command code.
4. Target paths are canonicalized and validated via
   `Service.validateTargets`. Paths that escape the repo root, contain
   `..`, or are absolute must be rejected.
5. SQLite schema changes are append-only. Add a new entry to the
   `migrations` slice in `internal/db/db.go` with a unique version
   number; never edit a previously released migration.

## Testing

- Every non-trivial code path in `workflow` should have a table-driven
  test in `internal/workflow/workflow_test.go`.
- `internal/cursoragent/fake_test.go` compiles a fake `agent` binary
  so the streaming/spawn/cancel paths are exercised without
  credentials or the real Cursor Agent CLI.
- TUI update-model tests live in `internal/tui/tui_test.go`; they
  drive `Model.Update` directly rather than launching the tea program.

## Commit style

Use conventional commits when possible:

- `feat: add new plan diff view`
- `fix: correct stale-snapshot check on Windows paths`
- `refactor: simplify runner event fan-out`
- `docs: update README approval flow`
- `test: add regression for concurrent-run refusal`

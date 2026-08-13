---
name: Axoflow MVP overhaul
overview: "Rebuild AxoFlow around one reliable local workflow: scan a repository, create a deterministic plan, explicitly approve the exact plan/repository snapshot, and execute it once through the documented Cursor Agent CLI from either Cobra or Bubble Tea. The redesign removes false safety claims, consolidates duplicated orchestration, adds cross-platform process handling and persistence guarantees, and verifies the complete path with CI and fake-agent end-to-end tests."
todos:
  - id: f1-baseline
    content: "F1: Clone/move to AxoFlow, persist workflow artifacts, establish build/test/CI baseline, and add failing regression tests."
    status: in_progress
  - id: f2-workflow
    content: "F2: Implement the authoritative approval/run state machine, versioned persistence, and new CLI contract."
    status: pending
  - id: f3-scan-plan
    content: "F3: Consolidate bounded deterministic scanning and repository-grounded canonical planning."
    status: pending
  - id: f4-cursor-agent
    content: "F4: Replace the obsolete adapter with the documented Cursor Agent process and streaming contract."
    status: pending
  - id: f5-tui
    content: "F5: Rebuild the Bubble Tea journey around review, approval, execution, errors, and cancellation."
    status: pending
  - id: f6-release
    content: "F6: Complete cross-platform E2E verification, documentation, security review, and final code review."
    status: pending
isProject: false
---

# AxoFlow MVP Overhaul

## Scope and evidence
- MVP: repository scan → deterministic plan → human review/approval → Cursor Agent execution, exposed through CLI and TUI.
- Breaking CLI/config changes are allowed. Hosted LLM planning, Claude/OpenCode execution, TypeScript adapter loading, and multi-provider chat are explicitly deferred.
- Current root cause: orchestration is duplicated across [`cmd/axoflow/commands`](cmd/axoflow/commands) and [`internal/tui/tui.go`](internal/tui/tui.go); `NeedsApproval` is metadata only, [`internal/runs/runner.go`](internal/runs/runner.go) executes drafts, policy checks are disconnected, and [`internal/adapters/runner/runner.go`](internal/adapters/runner/runner.go) invokes the obsolete `cursor --message` contract.
- Baseline build is not yet proven locally because Plan mode forbids cloning. First execution step will clone the repository, move the agent to that root, persist this plan as `plan.md` plus `History/`, and run the untouched build/tests.

## Requirements and operating assumptions
- Support Windows, macOS, and Linux with direct Go commands; Make remains optional.
- One local operator, one active run, and one repository per AxoFlow process.
- Estimated MVP envelope: up to 20,000 source/manifest files and 2 GB working trees; benchmark scan p95 ≤15 seconds on an 8-core SSD machine, plan generation p95 ≤2 seconds after scanning, and keep the TUI responsive while work runs.
- Stream child output incrementally; do not buffer an unbounded transcript. Default run timeout: 30 minutes, configurable.
- A cancelled/timed-out agent may already have edited files. Record `aborted` with `changes_may_exist`; never retry automatically.
- Require a Git worktree for live execution, record HEAD and dirty state, and never auto-reset user changes.

## Target architecture
```mermaid
flowchart LR
  CLI[CobraCLI] --> Workflow[WorkflowService]
  TUI[BubbleTeaTUI] --> Workflow
  Workflow --> Scanner[BoundedScanner]
  Workflow --> Planner[DeterministicPlanner]
  Workflow --> Store[SQLiteStore]
  Workflow --> Gate[ApprovalGate]
  Gate --> Cursor[CursorAgentRunner]
  Cursor --> Agent[agentCLI]
  Cursor --> Events[BoundedEventStream]
  Events --> Store
  Events --> TUI
```
- Add a single workflow service under [`internal/workflow`](internal/workflow) with `Scan`, `CreatePlan`, `ApprovePlan`, `DryRun`, `Execute`, and `Cancel`; all CLI/TUI actions call it.
- Use one Cursor Agent process per approved plan, not one stateless process per step. Compile the full reviewed plan, constraints, repository snapshot, and verification instructions into one prompt.
- Replace adapter-generic execution in the MVP path with a typed Cursor request/result contract. Keep non-MVP adapters out of default registration and documentation.

## Architecture, design, systems, and security gates
- Architecture decision: retain the Go/Cobra/Bubble Tea/SQLite stack and single-process design. Reject a rewrite, plugin framework expansion, queue, daemon, and external service because local single-user load does not justify them.
- Data invariants:
  - A live run starts only when `status=approved`, `approved_digest=current_plan_digest`, and the approved repository snapshot still matches.
  - A plan has at most one active run; transitions are validated centrally and persisted transactionally.
  - SQLite receives versioned, additive migrations; completed approval/run records survive restart.
  - Scan and plan output is stable for identical inputs through sorted traversal and canonical serialization.
- Applicable hazards to design out: H-09 breaking schema changes, H-15 missing timeout, H-18 ambiguous outcomes, H-37 nondeterministic jobs, H-42 unbounded results, H-46 no rollback, and H-48 untested failure paths.
- Systems controls: canonicalize every workspace/target path and reject escapes/symlink traversal (S-16/S-17); use argument arrays rather than shell strings; stream and flush progress (S-20); distinguish non-zero exit, signal, timeout, and cancellation (S-27); use atomic config replacement and bounded file/process I/O.
- Threat model: malicious repository text or goal content may try to redirect the delegated agent; a compromised dependency/CLI runs with the operator’s privileges. Protect repository boundaries, approval integrity, credentials, and audit metadata with canonical-path checks, exact-plan SHA-256 binding, `--workspace`, `--sandbox enabled`, bounded/redacted persisted output, and no secrets in argv/events.
- Invoke the documented Cursor contract: `agent -p --workspace <root> --output-format stream-json --stream-partial-output`; add `--force --trust` only after AxoFlow approval for live execution. Dry-run never spawns `agent`.
- Remove claims that AxoFlow can inspect/block commands generated inside Cursor; that cannot be guaranteed at this boundary. Present sandboxing, Cursor permissions, and residual user-level execution risk honestly.

## Phased execution
### F1 — Establish a reproducible baseline
- Clone/move into the project, persist `plan.md` and `History/`, run `go mod verify`, `go test ./...`, `go vet ./...`, and `go build ./cmd/axoflow` before edits.
- Add CI for supported OSes and focused failing tests that expose draft execution, obsolete Cursor argv, swallowed errors, and selection/current-plan mismatch.
- Normalize version/build metadata and make direct Go commands the cross-platform source of truth.
- Verification: untouched-baseline results are recorded; CI and local commands produce reproducible outcomes.

### F2 — Build the authoritative workflow and state machine
- Extend [`internal/models/models.go`](internal/models/models.go) with explicit plan/run transitions, canonical plan digest, approval timestamp, repository HEAD/dirty snapshot, and structured failure/cancellation reasons.
- Add versioned transactions/migrations in [`internal/db/db.go`](internal/db/db.go); preserve existing data additively where possible and back up/reject unknown schemas rather than silently resetting them.
- Implement [`internal/workflow`](internal/workflow) and make the runner re-check approval and snapshot at the final enforcement point.
- Change CLI semantics to `plan <goal>`, `approve <plan-id>`, `run <plan-id>`, and `run <plan-id> --dry-run`; remove immediate `run <goal>` execution.
- Verification: table-driven transition, tamper, stale-snapshot, concurrent-run, migration, and restart tests.

### F3 — Make scanning and deterministic planning trustworthy
- Consolidate rich/shallow scan forks behind the workflow; apply ignore rules, symlink/depth/file-count/size limits, cancellation, stable ordering, and explicit partial-scan errors.
- Refactor [`internal/planner/planner.go`](internal/planner/planner.go) to produce repository-grounded target paths, risks, verification instructions, and a canonical serialized plan; remove dead strategy/config claims from the MVP surface.
- Validate every target as a descendant of the canonical repository root before approval and again before execution.
- Verification: fixture repositories across Go/Node/Python, deterministic golden plans, path-escape/symlink tests, cancellation tests, and benchmark against the stated envelope.

### F4 — Implement the current Cursor Agent boundary
- Replace [`internal/adapters/cursor_cli.go`](internal/adapters/cursor_cli.go) and [`internal/adapters/runner/runner.go`](internal/adapters/runner/runner.go) with `agent` detection, version/auth diagnostics, documented argv, NDJSON event parsing, bounded/redacted persistence, timeout, and cross-platform process-tree cancellation.
- Fail fast on adapter/process errors; never continue into another invocation or return CLI exit 0 after failure.
- Use a fake `agent` executable in tests to verify argv, cwd, streaming, malformed events, large output, cancellation, timeout, and non-zero exits without credentials.
- Verification: full CLI workflow passes with the fake agent; one opt-in live smoke test validates installed Cursor Agent without entering CI.

### F5 — Redesign the TUI around the MVP journey
- Refactor [`internal/tui/tui.go`](internal/tui/tui.go) into explicit scan/plan/review/approved/running/result states backed by the workflow service.
- Make the highlighted plan the selected plan; show exact adapter, snapshot, risks, files/targets, and dry-run/live choice before approval.
- Add explicit approve/reject, live event streaming, cancel, typed errors, and post-run `changes_may_exist` guidance. Keep detailed scan/run views secondary; hide deferred LLM/provider features from the default journey.
- Verification: Bubble Tea update-model tests cover happy path, rejection, stale approval, scan failure, agent failure, cancellation, and keyboard/help consistency.

### F6 — Ship and review the MVP
- Add CLI/TUI end-to-end tests from scratch repo initialization through persisted run replay; test Windows path/process behavior and Unix cancellation.
- Rewrite [`README.md`](README.md), [`CONTRIBUTING.md`](CONTRIBUTING.md), examples, and help text with the real repository URL, current `agent` prerequisite, exact commands/keys, sandbox/residual-risk statement, troubleshooting, and rollback guidance.
- Run formatter, vet, full tests, race tests where supported, build matrix, security review, and final diff review. Fix blocking findings before declaring the MVP complete.
- Rollback: each phase remains buildable; state/schema changes are additive, and live target-repository edits are left in Git for operator review/revert rather than modified by rollback automation.

## Simplicity pass
- Keep: one binary, one workflow service, one SQLite store, deterministic planner, Bubble Tea, and one Cursor Agent integration.
- Defer from the MVP path: hosted/local LLM chat, Claude/OpenCode, adapter SDK loading, multi-provider switching, and speculative policy enforcement inside delegated agent tool calls.
- Remove or relabel documentation/UI that claims unavailable guarantees. No new service, queue, cache, or datastore is justified.

## Completion criteria
- Fresh install can execute the same scan → plan → approve → run workflow through CLI and TUI.
- Draft/tampered/stale plans cannot execute, and failures/cancellation return non-success with durable evidence.
- CI is green on supported OSes; fake-agent E2E tests prove the boundary; an opt-in live Cursor Agent smoke test succeeds.
- Documentation matches shipped commands and does not overstate isolation or command-blocking guarantees.
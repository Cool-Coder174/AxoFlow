# AxoFlow

**TUI-first orchestration for the Cursor Agent.**

```
   ┌──────────────────────────────────────┐
   │   ><(((º>    A x o F l o w          │
   │   scan → plan → approve → execute    │
   └──────────────────────────────────────┘
```

AxoFlow is a local, terminal-native control plane for coding agents. It
scans a repository, builds a deterministic execution plan, requires a
human approval that binds the plan's canonical digest and repository
snapshot, and then delegates execution to the [Cursor Agent CLI](https://docs.cursor.com/en/cli/overview).
Every state transition is persisted to a local SQLite database and every
run is replayable.

Non-goals for the current MVP: hosted LLM planning, Claude/OpenCode
execution, TypeScript adapter loading, and multi-provider chat.

## Prerequisites

- **Go 1.26** or newer
- **Git** (used to snapshot the working tree at approval time)
- **[Cursor Agent CLI](https://docs.cursor.com/en/cli/installation)** — the `agent` binary must be on your `PATH` for live execution

Install the agent (macOS/Linux):

```bash
curl https://cursor.com/install -fsS | bash
```

On Windows, follow the platform-specific instructions in the Cursor
documentation. Dry-run mode does not require the agent binary.

## Quick start

```bash
# Build from source
git clone https://github.com/Cool-Coder174/AxoFlow.git
cd AxoFlow
go build ./cmd/axoflow

# Initialize AxoFlow in your project
cd /path/to/your/project
axoflow init

# Scan, plan, approve, run
axoflow plan "add a health endpoint"
# → prints plan with a canonical digest and a short id
axoflow approve <plan-id>
# → locks digest + git HEAD; refuses execution on any drift
axoflow run <plan-id> --dry-run
# → previews the exact agent invocation without spawning it
axoflow run <plan-id>
# → live execution through the Cursor Agent CLI
```

Or run the TUI:

```bash
axoflow
```

## The MVP journey

```
┌────────┐   ┌──────┐   ┌─────────┐   ┌───────┐   ┌────────┐
│ scan   │──▶│ plan │──▶│ approve │──▶│ run   │──▶│ result │
└────────┘   └──────┘   └─────────┘   └───────┘   └────────┘
              digest     digest+HEAD    verify      done /
              set        bound          match       failed /
                                                    aborted /
                                                    cancelled
```

**Digest binding.** Every plan carries a SHA-256 canonical digest of its
content-bearing fields. Approval copies that digest into
`ApprovedDigest`. The runner refuses to execute if `Digest !=
ApprovedDigest` (tamper) or if the git HEAD at execution time differs
from the HEAD captured at approval (stale snapshot).

**Single active run.** A plan has at most one non-terminal run; a second
`run` attempt is refused with a typed error.

**Bounded target paths.** Every declared target path is canonicalized to
a repo-relative POSIX segment. Paths that escape the repo root (via
`..`, symlinks, or absolute paths) are rejected before approval and
re-checked at the enforcement point.

## CLI commands

| Command | Description |
|---|---|
| `axoflow` | Launch the TUI |
| `axoflow init` | Initialize AxoFlow in the current repo |
| `axoflow doctor` | Check environment and adapter health |
| `axoflow scan` | Scan the current repo and print its profile |
| `axoflow plan "<goal>"` | Create a draft plan (saved in status `ready`) |
| `axoflow approve <plan-id>` | Approve a plan (locks digest + git snapshot) |
| `axoflow reject <plan-id>` | Reject a plan so it cannot be executed |
| `axoflow run <plan-id>` | Execute an approved plan (live) |
| `axoflow run <plan-id> --dry-run` | Preview invocation without spawning the agent |
| `axoflow plans list` | List past plans |
| `axoflow runs list` | List past runs |
| `axoflow replay <run-id>` | Replay a run's event stream |
| `axoflow version` | Show version and build metadata |

## TUI keybindings

| Key | Action |
|---|---|
| `q` | Quit |
| `s` | Scan workspace |
| `n` | New plan (enter goal) |
| `p` | View plans; `j`/`k` to highlight |
| `A` | Approve highlighted plan |
| `R` | Reject highlighted plan |
| `X` | Dry-run highlighted plan |
| `x` | Execute highlighted plan (live) |
| `r` | View runs |
| `d` | Adapters / providers |
| `?` | Help |

The highlighted plan is always the "current plan" — no separate
selection state, so approve/run always operate on the row you're
looking at.

## Architecture

```
cmd/axoflow/                  CLI entrypoint (Cobra)
internal/
  workflow/                   Authoritative state machine (scan → plan
                              → approve → execute); the only path from
                              user input to child agent spawn
  cursoragent/                Cursor Agent boundary; single process per
                              approved plan, NDJSON streaming
  adapters/                   Adapter interface + cursor-agent stub
  planner/                    Deterministic plan generation
  repo/                       Repo scanner + module graph
  db/                         Versioned SQLite migrations
  models/                     Core data types with typed transitions
  tui/                        Bubble Tea TUI
```

## Security posture (honest)

- **Approval is durable and tamper-evident.** The runner cannot be
  tricked into executing a plan that differs from what was approved.
- **AxoFlow does not sandbox the child agent.** Once execution begins,
  the Cursor Agent runs with your user privileges. We pass `--workspace`
  and rely on Cursor's own permissions; there is no reliable way for
  AxoFlow to inspect or block every tool call the agent may make.
- **Aborted or cancelled runs may leave partial edits.** The `Run`
  record has `changes_may_exist=true` in that case; inspect `git
  status` before rerunning.
- **Do not run AxoFlow against a repository you do not trust.** Goal
  text and repository files feed into the prompt the agent sees.

## Development

Direct Go commands are the cross-platform source of truth. Make targets
mirror them:

```bash
go build ./cmd/axoflow      # or: make build
go test ./...               # or: make test
go test -race ./...         # or: make race
go vet ./...                # or: make vet
```

Continuous integration runs the build + vet + test matrix on Ubuntu,
macOS, and Windows plus a race-detector job on Linux (see
[.github/workflows/ci.yml](.github/workflows/ci.yml)).

## Contributing

See [CONTRIBUTING.md](./CONTRIBUTING.md).

## License

MIT — see [LICENSE](./LICENSE).

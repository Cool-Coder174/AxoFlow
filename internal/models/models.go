package models

import "time"

type PlanStatus string

// Plan lifecycle:
//
//	draft ─► ready ─► approved ─► running ─► done
//	          │           │           │       │
//	          ▼           ▼           ▼       ▼
//	       rejected    superseded   failed  aborted
//	                                        cancelled
//
// A plan is created as draft. Once its steps are fully populated it moves
// to ready. Approval binds a canonical digest and repository snapshot.
// Executing an approved plan transitions it through running to a terminal
// state (done, failed, aborted, cancelled). A plan may also be rejected
// prior to execution, or superseded when the repository state changes.
const (
	PlanStatusDraft      PlanStatus = "draft"
	PlanStatusReady      PlanStatus = "ready"
	PlanStatusApproved   PlanStatus = "approved"
	PlanStatusRejected   PlanStatus = "rejected"
	PlanStatusSuperseded PlanStatus = "superseded"
	PlanStatusRunning    PlanStatus = "running"
	PlanStatusDone       PlanStatus = "done"
	PlanStatusFailed     PlanStatus = "failed"
	PlanStatusAborted    PlanStatus = "aborted"
	PlanStatusCancelled  PlanStatus = "cancelled"
)

// IsTerminal reports whether a plan is in a final, non-transitionable state.
func (s PlanStatus) IsTerminal() bool {
	switch s {
	case PlanStatusDone, PlanStatusFailed, PlanStatusAborted, PlanStatusCancelled,
		PlanStatusRejected, PlanStatusSuperseded:
		return true
	}
	return false
}

// CanTransitionTo reports whether a transition is valid within the plan
// lifecycle. Central validation prevents states from silently regressing.
func (s PlanStatus) CanTransitionTo(next PlanStatus) bool {
	if s == next {
		return false
	}
	switch s {
	case PlanStatusDraft:
		return next == PlanStatusReady || next == PlanStatusRejected || next == PlanStatusSuperseded
	case PlanStatusReady:
		return next == PlanStatusApproved || next == PlanStatusRejected || next == PlanStatusSuperseded
	case PlanStatusApproved:
		return next == PlanStatusRunning || next == PlanStatusSuperseded || next == PlanStatusCancelled
	case PlanStatusRunning:
		return next == PlanStatusDone || next == PlanStatusFailed ||
			next == PlanStatusAborted || next == PlanStatusCancelled
	}
	return false
}

type RunStatus string

// Run lifecycle:
//
//	pending ─► running ─► done | failed | aborted | cancelled
const (
	RunStatusPending   RunStatus = "pending"
	RunStatusRunning   RunStatus = "running"
	RunStatusDone      RunStatus = "done"
	RunStatusFailed    RunStatus = "failed"
	RunStatusAborted   RunStatus = "aborted"
	RunStatusCancelled RunStatus = "cancelled"
)

// IsTerminal reports whether a run is in a final, non-transitionable state.
func (s RunStatus) IsTerminal() bool {
	switch s {
	case RunStatusDone, RunStatusFailed, RunStatusAborted, RunStatusCancelled:
		return true
	}
	return false
}

// RunReason is a structured, machine-checkable failure/abort/cancel reason.
type RunReason string

const (
	RunReasonNone           RunReason = ""
	RunReasonAdapterMissing RunReason = "adapter_missing"
	RunReasonAdapterFailed  RunReason = "adapter_failed"
	RunReasonTimeout        RunReason = "timeout"
	RunReasonCancelled      RunReason = "cancelled"
	RunReasonStaleSnapshot  RunReason = "stale_snapshot"
	RunReasonNotApproved    RunReason = "not_approved"
	RunReasonDigestMismatch RunReason = "digest_mismatch"
	RunReasonInternalError  RunReason = "internal_error"
)

type StepStatus string

const (
	StepStatusPending StepStatus = "pending"
	StepStatusRunning StepStatus = "running"
	StepStatusDone    StepStatus = "done"
	StepStatusSkipped StepStatus = "skipped"
	StepStatusFailed  StepStatus = "failed"
)

type EventKind string

const (
	EventPlanCreated  EventKind = "plan.created"
	EventRunStarted   EventKind = "run.started"
	EventStepStarted  EventKind = "step.started"
	EventStepDone     EventKind = "step.done"
	EventStepFailed   EventKind = "step.failed"
	EventRunDone      EventKind = "run.done"
	EventRunFailed    EventKind = "run.failed"
	EventScanDone     EventKind = "scan.done"
	EventAdapterCall  EventKind = "adapter.call"
	EventPolicyBlock  EventKind = "policy.block"
	EventMemoryUpdate EventKind = "memory.update"
	EventModuleScan   EventKind = "module.scan"
)

type Ecosystem string

const (
	EcosystemGo         Ecosystem = "go"
	EcosystemRust       Ecosystem = "rust"
	EcosystemNode       Ecosystem = "node"
	EcosystemTypeScript Ecosystem = "typescript"
	EcosystemPython     Ecosystem = "python"
	EcosystemDart       Ecosystem = "dart"
	EcosystemJava       Ecosystem = "java"
	EcosystemUnknown    Ecosystem = "unknown"
)

type Plan struct {
	ID            string     `json:"id"`
	Goal          string     `json:"goal"`
	RepoPath      string     `json:"repo_path"`
	RepoSummary   string     `json:"repo_summary"`
	Steps         []PlanStep `json:"steps"`
	Adapter       string     `json:"adapter"`
	RiskNotes     []string   `json:"risk_notes"`
	TargetModules []string   `json:"target_modules,omitempty"`
	TargetPaths   []string   `json:"target_paths,omitempty"`
	NeedsApproval bool       `json:"needs_approval"`
	Status        PlanStatus `json:"status"`
	// Digest is the canonical SHA-256 of a stable serialization of the plan's
	// content-bearing fields (goal, repo path, steps, adapter, targets, risks).
	// It is computed once at plan creation and never mutated. The runner
	// verifies ApprovedDigest == Digest at the moment of execution to detect
	// tampering or unrelated updates between approval and run.
	Digest string `json:"digest"`
	// ApprovedDigest captures the Digest at the moment of approval. If the
	// plan is later mutated (which should not happen), the runner refuses to
	// execute because ApprovedDigest != Digest.
	ApprovedDigest string    `json:"approved_digest,omitempty"`
	ApprovedAt     time.Time `json:"approved_at,omitempty"`
	// RepoHead and RepoDirty capture the git snapshot at approval so a stale
	// working tree can be detected and the plan rejected before execution.
	RepoHead  string    `json:"repo_head,omitempty"`
	RepoDirty bool      `json:"repo_dirty,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type PlanStep struct {
	ID          string     `json:"id"`
	Order       int        `json:"order"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Adapter     string     `json:"adapter"`
	Command     string     `json:"command,omitempty"`
	TargetPath  string     `json:"target_path,omitempty"`
	Status      StepStatus `json:"status"`
}

type Run struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"plan_id"`
	Adapter   string    `json:"adapter"`
	Status    RunStatus `json:"status"`
	DryRun    bool      `json:"dry_run"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`
	Error     string    `json:"error,omitempty"`
	// Reason is a structured failure/abort/cancel reason. The Error field
	// carries a human-readable message; Reason lets callers act on the class
	// of outcome without parsing text.
	Reason RunReason `json:"reason,omitempty"`
	// ChangesMayExist is set to true when the run was aborted, cancelled, or
	// timed out after the agent had already begun editing files. The operator
	// must inspect the working tree before rerunning.
	ChangesMayExist bool `json:"changes_may_exist,omitempty"`
}

type Event struct {
	ID        string    `json:"id"`
	RunID     string    `json:"run_id"`
	PlanID    string    `json:"plan_id"`
	StepID    string    `json:"step_id,omitempty"`
	Kind      EventKind `json:"kind"`
	Message   string    `json:"message"`
	Data      string    `json:"data,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type RepoProfile struct {
	ID             string      `json:"id"`
	Path           string      `json:"path"`
	Name           string      `json:"name"`
	IsGit          bool        `json:"is_git"`
	GitRemote      string      `json:"git_remote,omitempty"`
	Languages      []string    `json:"languages"`
	Frameworks     []string    `json:"frameworks"`
	Ecosystems     []Ecosystem `json:"ecosystems,omitempty"`
	PackageManager string      `json:"package_manager"`
	BuildCmd       string      `json:"build_cmd"`
	TestCmd        string      `json:"test_cmd"`
	LintCmd        string      `json:"lint_cmd"`
	DevCmd         string      `json:"dev_cmd"`
	IsMonorepo     bool        `json:"is_monorepo"`
	TopFiles       []string    `json:"top_files"`
	Fingerprint    string      `json:"fingerprint"`
	ModuleCount    int         `json:"module_count"`
	ScannedAt      time.Time   `json:"scanned_at"`
}

// --- Module Graph ---

type ModuleNode struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Path           string    `json:"path"`
	Ecosystem      Ecosystem `json:"ecosystem"`
	ManifestPath   string    `json:"manifest_path"`
	Role           string    `json:"role,omitempty"`
	BuildCmd       string    `json:"build_cmd,omitempty"`
	TestCmd        string    `json:"test_cmd,omitempty"`
	LintCmd        string    `json:"lint_cmd,omitempty"`
	Dependencies   []string  `json:"dependencies,omitempty"`
	Dependents     []string  `json:"dependents,omitempty"`
	Tags           []string  `json:"tags,omitempty"`
	DomainKeywords []string  `json:"domain_keywords,omitempty"`
	IsWorkspace    bool      `json:"is_workspace"`
	Version        string    `json:"version,omitempty"`
	Description    string    `json:"description,omitempty"`
}

type DependencyEdge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Kind    string `json:"kind"`
	IsLocal bool   `json:"is_local"`
}

type ModuleGraph struct {
	RepoPath string           `json:"repo_path"`
	Modules  []ModuleNode     `json:"modules"`
	Edges    []DependencyEdge `json:"edges"`
	ScanTime time.Time        `json:"scan_time"`
}

func (g *ModuleGraph) FindByPath(path string) *ModuleNode {
	for i := range g.Modules {
		if g.Modules[i].Path == path {
			return &g.Modules[i]
		}
	}
	return nil
}

func (g *ModuleGraph) FindByName(name string) *ModuleNode {
	for i := range g.Modules {
		if g.Modules[i].Name == name {
			return &g.Modules[i]
		}
	}
	return nil
}

func (g *ModuleGraph) ModulesForEcosystem(eco Ecosystem) []ModuleNode {
	var out []ModuleNode
	for _, m := range g.Modules {
		if m.Ecosystem == eco {
			out = append(out, m)
		}
	}
	return out
}

func (g *ModuleGraph) LocalDependenciesOf(moduleID string) []ModuleNode {
	var out []ModuleNode
	for _, e := range g.Edges {
		if e.From == moduleID && e.IsLocal {
			if m := g.FindByPath(e.To); m != nil {
				out = append(out, *m)
			}
		}
	}
	return out
}

func (g *ModuleGraph) Ecosystems() []Ecosystem {
	seen := make(map[Ecosystem]bool)
	for _, m := range g.Modules {
		seen[m.Ecosystem] = true
	}
	var out []Ecosystem
	for e := range seen {
		out = append(out, e)
	}
	return out
}

func (g *ModuleGraph) FindByID(id string) *ModuleNode {
	for i := range g.Modules {
		if g.Modules[i].ID == id {
			return &g.Modules[i]
		}
	}
	return nil
}

func (g *ModuleGraph) RelationshipsOf(modulePath string) (deps []ModuleNode, dependents []ModuleNode, edges []DependencyEdge) {
	for _, e := range g.Edges {
		if e.From == modulePath {
			edges = append(edges, e)
			if m := g.FindByPath(e.To); m != nil {
				deps = append(deps, *m)
			}
		}
		if e.To == modulePath {
			edges = append(edges, e)
			if m := g.FindByPath(e.From); m != nil {
				dependents = append(dependents, *m)
			}
		}
	}
	return
}

// --- Repo Memory ---

type NoteKind string

const (
	NoteArchitecture NoteKind = "architecture"
	NoteModule       NoteKind = "module"
	NoteRelationship NoteKind = "relationship"
	NoteCommand      NoteKind = "command"
	NoteDomain       NoteKind = "domain"
	NoteRunResult    NoteKind = "run_result"
)

type MemoryNote struct {
	ID              string    `json:"id"`
	RepoPath        string    `json:"repo_path"`
	Kind            NoteKind  `json:"kind"`
	Subject         string    `json:"subject"`
	Body            string    `json:"body"`
	ModuleID        string    `json:"module_id,omitempty"`
	RelatedModuleID string    `json:"related_module_id,omitempty"`
	Tags            []string  `json:"tags,omitempty"`
	Source          string    `json:"source,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type RepoMemory struct {
	RepoPath            string       `json:"repo_path"`
	Fingerprint         string       `json:"fingerprint"`
	GitRemote           string       `json:"git_remote,omitempty"`
	SchemaVersion       int          `json:"schema_version"`
	LastScannedAt       time.Time    `json:"last_scanned_at"`
	Ecosystems          []Ecosystem  `json:"ecosystems,omitempty"`
	ModuleNames         []string     `json:"module_names,omitempty"`
	Notes               []MemoryNote `json:"notes"`
	KnownCommands       []string     `json:"known_commands"`
	PriorTargets        []string     `json:"prior_targets"`
	ArchitectureSummary string       `json:"architecture_summary"`
}

const MemorySchemaVersion = 2

// --- Adapter Execution ---

type ExecutionEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Kind      string    `json:"kind"`
	Message   string    `json:"message"`
	Data      string    `json:"data,omitempty"`
}

type AdapterExecutionResult struct {
	AdapterName string           `json:"adapter_name"`
	StepID      string           `json:"step_id"`
	Success     bool             `json:"success"`
	ExitCode    int              `json:"exit_code"`
	Stdout      string           `json:"stdout"`
	Stderr      string           `json:"stderr"`
	DryRun      bool             `json:"dry_run"`
	Duration    time.Duration    `json:"duration"`
	Events      []ExecutionEvent `json:"events"`
	Error       string           `json:"error,omitempty"`
}

// --- Existing ---

type Skill struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
}

type PolicyRule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enforce     bool   `json:"enforce"`
}

type Policy struct {
	RequireApproval  bool         `json:"require_approval"`
	BlockDestructive bool         `json:"block_destructive"`
	LocalOnly        bool         `json:"local_only"`
	AllowPaths       []string     `json:"allow_paths"`
	BlockPaths       []string     `json:"block_paths"`
	Rules            []PolicyRule `json:"rules"`
}

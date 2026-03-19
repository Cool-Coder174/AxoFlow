package models

import "time"

type PlanStatus string

const (
	PlanStatusDraft    PlanStatus = "draft"
	PlanStatusReady    PlanStatus = "ready"
	PlanStatusApproved PlanStatus = "approved"
	PlanStatusRunning  PlanStatus = "running"
	PlanStatusDone     PlanStatus = "done"
	PlanStatusFailed   PlanStatus = "failed"
)

type RunStatus string

const (
	RunStatusPending  RunStatus = "pending"
	RunStatusRunning  RunStatus = "running"
	RunStatusDone     RunStatus = "done"
	RunStatusFailed   RunStatus = "failed"
	RunStatusAborted  RunStatus = "aborted"
)

type StepStatus string

const (
	StepStatusPending  StepStatus = "pending"
	StepStatusRunning  StepStatus = "running"
	StepStatusDone     StepStatus = "done"
	StepStatusSkipped  StepStatus = "skipped"
	StepStatusFailed   StepStatus = "failed"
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
)

type Plan struct {
	ID          string     `json:"id"`
	Goal        string     `json:"goal"`
	RepoPath    string     `json:"repo_path"`
	RepoSummary string     `json:"repo_summary"`
	Steps       []PlanStep `json:"steps"`
	Adapter     string     `json:"adapter"`
	RiskNotes   []string   `json:"risk_notes"`
	NeedsApproval bool    `json:"needs_approval"`
	Status      PlanStatus `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type PlanStep struct {
	ID          string     `json:"id"`
	Order       int        `json:"order"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Adapter     string     `json:"adapter"`
	Command     string     `json:"command,omitempty"`
	Status      StepStatus `json:"status"`
}

type Run struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"plan_id"`
	Adapter   string    `json:"adapter"`
	Status    RunStatus `json:"status"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at,omitempty"`
	Error     string    `json:"error,omitempty"`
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
	ID            string    `json:"id"`
	Path          string    `json:"path"`
	Name          string    `json:"name"`
	IsGit         bool      `json:"is_git"`
	Languages     []string  `json:"languages"`
	Frameworks    []string  `json:"frameworks"`
	PackageManager string   `json:"package_manager"`
	BuildCmd      string    `json:"build_cmd"`
	TestCmd       string    `json:"test_cmd"`
	LintCmd       string    `json:"lint_cmd"`
	DevCmd        string    `json:"dev_cmd"`
	IsMonorepo    bool      `json:"is_monorepo"`
	TopFiles      []string  `json:"top_files"`
	Fingerprint   string    `json:"fingerprint"`
	ScannedAt     time.Time `json:"scanned_at"`
}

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
	RequireApproval   bool       `json:"require_approval"`
	BlockDestructive  bool       `json:"block_destructive"`
	LocalOnly         bool       `json:"local_only"`
	AllowPaths        []string   `json:"allow_paths"`
	BlockPaths        []string   `json:"block_paths"`
	Rules             []PolicyRule `json:"rules"`
}

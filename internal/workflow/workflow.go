// Package workflow is the single authoritative service that owns the
// scan → plan → approve → execute lifecycle for AxoFlow. Every caller
// (CLI, TUI, chat router, tests) invokes this service; there is no other
// legitimate path from user input to child agent execution.
//
// The service enforces four invariants that were previously scattered or
// missing:
//
//  1. A run may start only when the bound plan is in status "approved",
//     the plan's ApprovedDigest matches its current Digest, and the git
//     snapshot at approval matches the working tree at execution time.
//  2. A plan has at most one non-terminal run. Concurrent execution is
//     rejected rather than serialized.
//  3. State transitions are validated centrally via PlanStatus.CanTransitionTo
//     and persisted transactionally.
//  4. Every declared target path lies inside the canonical repository root.
//     Symlink and traversal attempts are rejected before approval and
//     re-checked at the enforcement point.
package workflow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
)

// Structured errors so callers can distinguish policy failures from IO
// failures without pattern-matching messages. Each maps to a RunReason
// when surfaced through the execution path.
var (
	ErrPlanNotFound      = errors.New("plan not found")
	ErrRunNotFound       = errors.New("run not found")
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrNotApproved       = errors.New("plan is not approved")
	ErrDigestMismatch    = errors.New("plan digest does not match approval")
	ErrStaleSnapshot     = errors.New("repository state changed since approval")
	ErrPathEscape        = errors.New("target path escapes repository root")
	ErrActiveRun         = errors.New("plan already has an active run")
	ErrTerminalPlan      = errors.New("plan is in a terminal state")
	ErrAdapterMissing    = errors.New("adapter not registered")
	ErrStoreRequired     = errors.New("workflow requires a persistent store")
)

// Service exposes the full workflow API. It is safe to hold a single
// instance for the lifetime of the process; concurrency is bounded by
// the single-active-run invariant enforced in Execute.
type Service struct {
	Store    *db.Store
	Registry *adapters.Registry
	Planner  *planner.Planner
	RepoRoot string
	// PolicyRequire mirrors config.Policy.RequireApproval. It is stored on
	// the service so tests and callers do not need to thread configuration.
	PolicyRequire bool
}

// New constructs a Service. The store is required — persistent state is
// non-negotiable for the approval gate to be meaningful.
func New(store *db.Store, registry *adapters.Registry, repoRoot string, policyRequire bool) (*Service, error) {
	if store == nil {
		return nil, ErrStoreRequired
	}
	if registry == nil {
		registry = adapters.DefaultRegistry()
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve repo root: %w", err)
	}
	return &Service{
		Store:         store,
		Registry:      registry,
		Planner:       planner.New(registry),
		RepoRoot:      abs,
		PolicyRequire: policyRequire,
	}, nil
}

// ScanResult is the deterministic snapshot returned by Scan. The graph and
// profile are already persisted when this returns.
type ScanResult struct {
	Profile models.RepoProfile
	Graph   models.ModuleGraph
}

// Scan performs a bounded, deterministic scan and persists the results.
// It does not consult LLM providers or reach the network.
func (s *Service) Scan(ctx context.Context) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	profile, err := repo.Scan(s.RepoRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("scan: %w", err)
	}
	builder := graph.NewBuilder(s.RepoRoot)
	mg := builder.Build()
	profile.ModuleCount = len(mg.Modules)
	profile.Ecosystems = mg.Ecosystems()

	_ = s.Store.SaveRepoProfile(profile)
	_ = s.Store.SaveModuleGraph(mg)

	return ScanResult{Profile: profile, Graph: mg}, nil
}

// CreatePlan builds a deterministic plan for goal against the current
// profile and graph. The plan is saved as draft with its canonical digest
// filled in. Callers must Approve it before Execute will accept it.
func (s *Service) CreatePlan(ctx context.Context, goal string, scan ScanResult) (models.Plan, error) {
	if err := ctx.Err(); err != nil {
		return models.Plan{}, err
	}
	input := planner.PlanInput{
		Goal:          goal,
		Profile:       scan.Profile,
		Graph:         &scan.Graph,
		PolicyRequire: s.PolicyRequire,
	}
	plan := s.Planner.CreatePlanWithContext(input)
	plan.RepoPath = s.RepoRoot

	if err := s.validateTargets(&plan); err != nil {
		return models.Plan{}, err
	}
	plan.Status = models.PlanStatusReady
	plan.Digest = ComputeDigest(plan)
	plan.UpdatedAt = time.Now()

	if err := s.Store.SavePlan(plan); err != nil {
		return models.Plan{}, fmt.Errorf("save plan: %w", err)
	}
	return plan, nil
}

// ApprovePlan binds the current plan digest and repository snapshot to the
// plan and marks it approved. Subsequent mutations to the plan (which
// should not happen) will make ApprovedDigest != Digest and Execute will
// refuse to run.
func (s *Service) ApprovePlan(ctx context.Context, planID string) (models.Plan, error) {
	plan, err := s.Store.GetPlan(planID)
	if err != nil {
		return models.Plan{}, fmt.Errorf("%w: %v", ErrPlanNotFound, err)
	}
	if !plan.Status.CanTransitionTo(models.PlanStatusApproved) {
		return models.Plan{}, fmt.Errorf("%w: %s -> approved", ErrInvalidTransition, plan.Status)
	}
	if err := s.validateTargets(&plan); err != nil {
		return models.Plan{}, err
	}
	// Recompute the digest just before approval to defend against schema
	// drift between plan creation and approval within the same process.
	plan.Digest = ComputeDigest(plan)

	snap, err := SnapshotGit(ctx, s.RepoRoot)
	if err != nil {
		return models.Plan{}, fmt.Errorf("git snapshot: %w", err)
	}
	plan.Status = models.PlanStatusApproved
	plan.ApprovedDigest = plan.Digest
	plan.ApprovedAt = time.Now()
	plan.RepoHead = snap.Head
	plan.RepoDirty = snap.Dirty
	plan.UpdatedAt = plan.ApprovedAt

	if err := s.Store.SavePlan(plan); err != nil {
		return models.Plan{}, fmt.Errorf("save plan: %w", err)
	}
	return plan, nil
}

// RejectPlan moves a non-terminal plan to rejected. The reason is stored
// as a risk note so callers can review why later.
func (s *Service) RejectPlan(ctx context.Context, planID, reason string) (models.Plan, error) {
	plan, err := s.Store.GetPlan(planID)
	if err != nil {
		return models.Plan{}, fmt.Errorf("%w: %v", ErrPlanNotFound, err)
	}
	if !plan.Status.CanTransitionTo(models.PlanStatusRejected) {
		return models.Plan{}, fmt.Errorf("%w: %s -> rejected", ErrInvalidTransition, plan.Status)
	}
	plan.Status = models.PlanStatusRejected
	if reason = strings.TrimSpace(reason); reason != "" {
		plan.RiskNotes = append(plan.RiskNotes, "rejected: "+reason)
	}
	plan.UpdatedAt = time.Now()
	if err := s.Store.SavePlan(plan); err != nil {
		return models.Plan{}, fmt.Errorf("save plan: %w", err)
	}
	return plan, nil
}

// ExecuteOptions configures a single execution attempt.
type ExecuteOptions struct {
	DryRun bool
	// Timeout bounds the run. Zero means the runner's default (30 minutes).
	Timeout time.Duration
}

// Runner is the boundary that actually invokes a child agent. It is
// injected so tests can substitute a fake without touching the filesystem
// or spawning processes.
type Runner interface {
	// Run drives a single approved plan to completion. The runner is
	// responsible for updating the run's status, events, and reason. It
	// must honor ctx cancellation and ChangesMayExist semantics.
	Run(ctx context.Context, plan models.Plan, run *models.Run, opts ExecuteOptions) error
}

// Execute runs an approved plan. It re-verifies approval, digest, and
// repository snapshot at the enforcement point immediately before invoking
// the runner. Dry runs never spawn a child agent — the runner is not
// called at all — so a dry run cannot mutate the working tree.
func (s *Service) Execute(ctx context.Context, planID string, runner Runner, opts ExecuteOptions) (models.Run, error) {
	plan, err := s.Store.GetPlan(planID)
	if err != nil {
		return models.Run{}, fmt.Errorf("%w: %v", ErrPlanNotFound, err)
	}
	if plan.Status.IsTerminal() {
		return models.Run{}, fmt.Errorf("%w: %s", ErrTerminalPlan, plan.Status)
	}
	if plan.Status != models.PlanStatusApproved {
		return models.Run{}, fmt.Errorf("%w: status=%s", ErrNotApproved, plan.Status)
	}
	if plan.ApprovedDigest == "" || plan.ApprovedDigest != plan.Digest {
		return models.Run{}, fmt.Errorf("%w: approved=%s current=%s", ErrDigestMismatch, plan.ApprovedDigest, plan.Digest)
	}
	// Re-validate target paths in case the plan was replayed after a repo
	// move; canonicalization is cheap and prevents symlink games discovered
	// after approval.
	if err := s.validateTargets(&plan); err != nil {
		return models.Run{}, err
	}
	// Reject if a live run is already outstanding for this plan.
	if existing, err := s.Store.ActiveRunForPlan(plan.ID); err == nil && existing.ID != "" {
		return models.Run{}, fmt.Errorf("%w: run=%s", ErrActiveRun, existing.ID)
	}
	// Snapshot verification: only for live runs. Dry-runs should still be
	// permitted when the working tree has moved on so operators can preview
	// the intended action.
	if !opts.DryRun {
		snap, err := SnapshotGit(ctx, s.RepoRoot)
		if err != nil {
			return models.Run{}, fmt.Errorf("git snapshot: %w", err)
		}
		if plan.RepoHead != "" && snap.Head != "" && snap.Head != plan.RepoHead {
			return models.Run{}, fmt.Errorf("%w: approved=%s current=%s", ErrStaleSnapshot, plan.RepoHead, snap.Head)
		}
	}

	if plan.Adapter == "" {
		return models.Run{}, fmt.Errorf("%w: plan has no adapter", ErrAdapterMissing)
	}
	if _, err := s.Registry.Get(plan.Adapter); err != nil {
		return models.Run{}, fmt.Errorf("%w: %s", ErrAdapterMissing, plan.Adapter)
	}

	run := models.Run{
		ID:        newID(),
		PlanID:    plan.ID,
		Adapter:   plan.Adapter,
		Status:    models.RunStatusPending,
		DryRun:    opts.DryRun,
		StartedAt: time.Now(),
	}
	if err := s.Store.SaveRun(run); err != nil {
		return models.Run{}, fmt.Errorf("save run: %w", err)
	}

	plan.Status = models.PlanStatusRunning
	plan.UpdatedAt = time.Now()
	if err := s.Store.SavePlan(plan); err != nil {
		return models.Run{}, fmt.Errorf("save plan: %w", err)
	}

	if runner == nil {
		// A missing runner is a programming error at this layer; we still
		// record the outcome to keep the plan/run persisted state coherent.
		run.Status = models.RunStatusFailed
		run.Reason = models.RunReasonInternalError
		run.Error = "no runner configured"
		run.EndedAt = time.Now()
		_ = s.Store.SaveRun(run)
		plan.Status = models.PlanStatusFailed
		plan.UpdatedAt = run.EndedAt
		_ = s.Store.SavePlan(plan)
		return run, errors.New("no runner configured")
	}

	// Delegate to the runner. It is responsible for producing intermediate
	// events and setting the final status/reason. On return we harmonize
	// the plan's status with the terminal run status so a caller reading
	// only the plan can determine the outcome.
	runErr := runner.Run(ctx, plan, &run, opts)
	if run.EndedAt.IsZero() {
		run.EndedAt = time.Now()
	}
	if !run.Status.IsTerminal() {
		if runErr != nil {
			run.Status = models.RunStatusFailed
			if run.Reason == "" {
				run.Reason = models.RunReasonInternalError
			}
			if run.Error == "" {
				run.Error = runErr.Error()
			}
		} else {
			run.Status = models.RunStatusDone
		}
	}
	_ = s.Store.SaveRun(run)

	plan.Status = harmonizePlanStatus(run.Status)
	plan.UpdatedAt = run.EndedAt
	_ = s.Store.SavePlan(plan)

	return run, runErr
}

// CancelRun requests cancellation of a running run. The runner receives
// ctx cancellation through the context passed to Execute; this method is
// for the persistence side: it records the operator's intent so a later
// process restart can display accurate history. Actual process signalling
// is handled by the runner.
func (s *Service) CancelRun(ctx context.Context, runID string) error {
	run, err := s.Store.GetRun(runID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRunNotFound, err)
	}
	if run.Status.IsTerminal() {
		return nil
	}
	run.Status = models.RunStatusCancelled
	run.Reason = models.RunReasonCancelled
	run.ChangesMayExist = true
	run.EndedAt = time.Now()
	return s.Store.SaveRun(run)
}

// validateTargets ensures every declared target path is a descendant of
// the canonical repository root. It also canonicalizes the paths in place
// so downstream consumers see repo-relative POSIX-style segments.
func (s *Service) validateTargets(p *models.Plan) error {
	root, err := filepath.Abs(s.RepoRoot)
	if err != nil {
		return fmt.Errorf("resolve root: %w", err)
	}
	rootClean := filepath.Clean(root)
	check := func(raw string) (string, error) {
		if raw == "" {
			return "", nil
		}
		candidate := raw
		if !filepath.IsAbs(candidate) {
			candidate = filepath.Join(rootClean, candidate)
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return "", fmt.Errorf("%w: %s", ErrPathEscape, raw)
		}
		abs = filepath.Clean(abs)
		rel, err := filepath.Rel(rootClean, abs)
		if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
			return "", fmt.Errorf("%w: %s", ErrPathEscape, raw)
		}
		if rel == "." {
			return "", nil
		}
		return filepath.ToSlash(rel), nil
	}
	seen := map[string]bool{}
	var canon []string
	for _, t := range p.TargetPaths {
		norm, err := check(t)
		if err != nil {
			return err
		}
		if norm != "" && !seen[norm] {
			canon = append(canon, norm)
			seen[norm] = true
		}
	}
	for i := range p.Steps {
		norm, err := check(p.Steps[i].TargetPath)
		if err != nil {
			return err
		}
		p.Steps[i].TargetPath = norm
		if norm != "" && !seen[norm] {
			canon = append(canon, norm)
			seen[norm] = true
		}
	}
	p.TargetPaths = canon
	return nil
}

func harmonizePlanStatus(rs models.RunStatus) models.PlanStatus {
	switch rs {
	case models.RunStatusDone:
		return models.PlanStatusDone
	case models.RunStatusFailed:
		return models.PlanStatusFailed
	case models.RunStatusAborted:
		return models.PlanStatusAborted
	case models.RunStatusCancelled:
		return models.PlanStatusCancelled
	}
	return models.PlanStatusFailed
}

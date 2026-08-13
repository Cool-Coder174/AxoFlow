package workflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
)

// harness creates an isolated store on a scratch directory and returns a
// workflow service plus a temp repository root. It ensures the store is
// closed on test cleanup.
func harness(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	repoRoot := t.TempDir()
	// Seed a manifest so the scanner produces a stable non-empty profile.
	if err := os.WriteFile(filepath.Join(repoRoot, "go.mod"), []byte("module example.com/test\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatalf("seed go.mod: %v", err)
	}

	svc, err := New(store, adapters.DefaultRegistry(), repoRoot, true)
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return svc, repoRoot
}

// fakeRunner captures whether Run was invoked and lets tests script the
// terminal status and reason. It is not concurrent — one run at a time.
type fakeRunner struct {
	calls  int
	status models.RunStatus
	reason models.RunReason
	err    error
	wait   time.Duration
}

func (f *fakeRunner) Run(ctx context.Context, plan models.Plan, run *models.Run, opts ExecuteOptions) error {
	f.calls++
	if f.wait > 0 {
		select {
		case <-time.After(f.wait):
		case <-ctx.Done():
			run.Status = classifyCtxErr(ctx.Err())
			run.Reason = classifyCtxReason(ctx.Err())
			run.EndedAt = time.Now()
			return ctx.Err()
		}
	}
	if f.status != "" {
		run.Status = f.status
	} else {
		run.Status = models.RunStatusDone
	}
	if f.reason != "" {
		run.Reason = f.reason
	}
	run.EndedAt = time.Now()
	return f.err
}

// TestCreateAndApprovePlan proves the happy-path digest / snapshot binding.
func TestCreateAndApprovePlan(t *testing.T) {
	svc, _ := harness(t)
	ctx := context.Background()

	scan, err := svc.Scan(ctx)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	plan, err := svc.CreatePlan(ctx, "add a hello endpoint", scan)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	if plan.Status != models.PlanStatusReady {
		t.Fatalf("expected ready, got %s", plan.Status)
	}
	if plan.Digest == "" {
		t.Fatal("expected digest to be populated on create")
	}
	if plan.ApprovedDigest != "" {
		t.Fatalf("draft plan should not carry ApprovedDigest, got %q", plan.ApprovedDigest)
	}

	approved, err := svc.ApprovePlan(ctx, plan.ID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != models.PlanStatusApproved {
		t.Fatalf("expected approved, got %s", approved.Status)
	}
	if approved.ApprovedDigest != plan.Digest {
		t.Fatalf("approved digest %q != plan digest %q", approved.ApprovedDigest, plan.Digest)
	}
	if approved.ApprovedAt.IsZero() {
		t.Fatal("expected ApprovedAt to be set")
	}
}

// TestExecuteRefusesUnapprovedPlan is the core regression: the previous
// runner accepted draft plans, letting an operator skip the approval gate.
// The workflow service must refuse.
func TestExecuteRefusesUnapprovedPlan(t *testing.T) {
	svc, _ := harness(t)
	ctx := context.Background()
	scan, _ := svc.Scan(ctx)
	plan, err := svc.CreatePlan(ctx, "fix bug", scan)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}

	runner := &fakeRunner{}
	_, err = svc.Execute(ctx, plan.ID, runner, ExecuteOptions{DryRun: true})
	if !errors.Is(err, ErrNotApproved) {
		t.Fatalf("expected ErrNotApproved, got %v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("runner was invoked despite refusal (%d calls)", runner.calls)
	}
}

// TestExecuteRefusesTamperedPlan ensures that if a plan is mutated after
// approval its digest no longer matches ApprovedDigest and execution is
// refused with a distinct error class.
func TestExecuteRefusesTamperedPlan(t *testing.T) {
	svc, _ := harness(t)
	ctx := context.Background()
	scan, _ := svc.Scan(ctx)
	plan, _ := svc.CreatePlan(ctx, "add feature", scan)
	approved, err := svc.ApprovePlan(ctx, plan.ID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}

	approved.Goal = "malicious goal"
	approved.Digest = ComputeDigest(approved)
	if err := svc.Store.SavePlan(approved); err != nil {
		t.Fatalf("save tampered: %v", err)
	}

	_, err = svc.Execute(ctx, plan.ID, &fakeRunner{}, ExecuteOptions{})
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("expected ErrDigestMismatch, got %v", err)
	}
}

// TestExecuteHonorsApprovedPlan proves the happy path — approved plan,
// clean snapshot, runner invoked exactly once, plan and run terminate.
func TestExecuteHonorsApprovedPlan(t *testing.T) {
	svc, _ := harness(t)
	ctx := context.Background()
	scan, _ := svc.Scan(ctx)
	plan, _ := svc.CreatePlan(ctx, "add feature", scan)
	if _, err := svc.ApprovePlan(ctx, plan.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	runner := &fakeRunner{status: models.RunStatusDone}
	run, err := svc.Execute(ctx, plan.ID, runner, ExecuteOptions{DryRun: true})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("expected 1 runner call, got %d", runner.calls)
	}
	if run.Status != models.RunStatusDone {
		t.Fatalf("expected done, got %s", run.Status)
	}

	refreshed, _ := svc.Store.GetPlan(plan.ID)
	if refreshed.Status != models.PlanStatusDone {
		t.Fatalf("expected plan.done, got %s", refreshed.Status)
	}
}

// TestPlanStatusTransitions verifies the transition matrix. Every allowed
// transition returns true; a small set of disallowed transitions confirms
// negative cases.
func TestPlanStatusTransitions(t *testing.T) {
	allowed := []struct{ from, to models.PlanStatus }{
		{models.PlanStatusDraft, models.PlanStatusReady},
		{models.PlanStatusReady, models.PlanStatusApproved},
		{models.PlanStatusReady, models.PlanStatusRejected},
		{models.PlanStatusApproved, models.PlanStatusRunning},
		{models.PlanStatusRunning, models.PlanStatusDone},
		{models.PlanStatusRunning, models.PlanStatusFailed},
		{models.PlanStatusRunning, models.PlanStatusCancelled},
	}
	for _, c := range allowed {
		if !c.from.CanTransitionTo(c.to) {
			t.Errorf("expected %s -> %s to be allowed", c.from, c.to)
		}
	}
	disallowed := []struct{ from, to models.PlanStatus }{
		{models.PlanStatusDraft, models.PlanStatusApproved},   // must be ready first
		{models.PlanStatusDone, models.PlanStatusRunning},     // terminal
		{models.PlanStatusApproved, models.PlanStatusDone},    // must be running first
		{models.PlanStatusRejected, models.PlanStatusApproved},
	}
	for _, c := range disallowed {
		if c.from.CanTransitionTo(c.to) {
			t.Errorf("expected %s -> %s to be disallowed", c.from, c.to)
		}
	}
}

// TestValidateTargetsRejectsEscape proves that paths outside the repo
// root are rejected during CreatePlan. This defends against an LLM or
// injected memory note that produces a target like ../../etc/passwd.
func TestValidateTargetsRejectsEscape(t *testing.T) {
	svc, _ := harness(t)
	plan := models.Plan{
		ID:          "test",
		RepoPath:    svc.RepoRoot,
		TargetPaths: []string{"../outside"},
		Status:      models.PlanStatusDraft,
	}
	err := svc.validateTargets(&plan)
	if !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape, got %v", err)
	}
}

// TestDigestStability verifies the canonical digest does not depend on
// map ordering or on fields excluded from the canonical form.
func TestDigestStability(t *testing.T) {
	p := models.Plan{
		Goal:          "x",
		RepoPath:      "/repo",
		Adapter:       "cursor-agent",
		NeedsApproval: true,
		TargetPaths:   []string{"a", "b"},
		Steps: []models.PlanStep{
			{Order: 1, Title: "s1", Description: "d1"},
			{Order: 2, Title: "s2", Description: "d2"},
		},
	}
	d1 := ComputeDigest(p)
	// Mutating fields not in the canonical form must not change the digest.
	p.ID = "different"
	p.Status = models.PlanStatusApproved
	p.CreatedAt = time.Now()
	p.UpdatedAt = time.Now().Add(time.Hour)
	d2 := ComputeDigest(p)
	if d1 != d2 {
		t.Fatalf("digest changed for non-canonical mutation: %s vs %s", d1, d2)
	}
	// Mutating a canonical field must change the digest.
	p.Goal = "y"
	d3 := ComputeDigest(p)
	if d1 == d3 {
		t.Fatal("digest did not change for canonical mutation")
	}
}

// TestExecuteRefusesConcurrentRun ensures the single-active-run invariant
// holds — a second Execute against the same plan while another is in
// flight is rejected with ErrActiveRun.
func TestExecuteRefusesConcurrentRun(t *testing.T) {
	svc, _ := harness(t)
	ctx := context.Background()
	scan, _ := svc.Scan(ctx)
	plan, _ := svc.CreatePlan(ctx, "x", scan)
	_, _ = svc.ApprovePlan(ctx, plan.ID)

	// Manually seed an active run so we don't need a real goroutine.
	active := models.Run{
		ID:        "active-1",
		PlanID:    plan.ID,
		Adapter:   plan.Adapter,
		Status:    models.RunStatusRunning,
		StartedAt: time.Now(),
	}
	if err := svc.Store.SaveRun(active); err != nil {
		t.Fatalf("seed run: %v", err)
	}

	_, err := svc.Execute(ctx, plan.ID, &fakeRunner{}, ExecuteOptions{})
	if !errors.Is(err, ErrActiveRun) {
		t.Fatalf("expected ErrActiveRun, got %v", err)
	}
}

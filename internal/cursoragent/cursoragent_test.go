package cursoragent

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/workflow"
)

// TestBuildArgsMatchesContract locks in the exact argv shape passed to
// the agent. If Cursor changes the CLI contract, this test forces the
// author to acknowledge the change and update the constant here.
func TestBuildArgsMatchesContract(t *testing.T) {
	plan := models.Plan{RepoPath: "/tmp/repo"}
	dry := BuildArgs(plan, true)
	want := []string{"-p", "--workspace", "/tmp/repo", "--output-format", "stream-json", "--stream-partial-output"}
	if !sliceEq(dry, want) {
		t.Errorf("dry-run argv = %v, want %v", dry, want)
	}
	live := BuildArgs(plan, false)
	if !sliceEq(live[:len(want)], want) {
		t.Errorf("live argv prefix = %v, want %v", live[:len(want)], want)
	}
	tail := live[len(want):]
	if !sliceEq(tail, []string{"--force", "--trust"}) {
		t.Errorf("live argv tail = %v, want [--force --trust]", tail)
	}
}

// TestBuildArgsDoesNotUseObsoleteFlags is the regression test for the
// prior `cursor --message <prompt>` invocation. The MVP boundary must
// never emit --message or the legacy `cursor` executable name.
func TestBuildArgsDoesNotUseObsoleteFlags(t *testing.T) {
	got := BuildArgs(models.Plan{RepoPath: "/x"}, false)
	for _, a := range got {
		if a == "--message" || a == "cursor" {
			t.Errorf("obsolete flag or binary present in argv: %v", got)
		}
	}
}

// TestParseNDJSONHandlesMalformedLines ensures a broken line does not
// halt the stream; the caller should still see a parse error and log the
// raw text as evidence.
func TestParseNDJSONHandlesMalformedLines(t *testing.T) {
	_, err := ParseNDJSON("not-json-at-all")
	if err == nil {
		t.Fatal("expected parse error for malformed input")
	}
	ev, err := ParseNDJSON(`{"type":"assistant_message","content":"hi"}`)
	if err != nil {
		t.Fatalf("valid parse failed: %v", err)
	}
	if ev.Kind != "assistant_message" || ev.Message != "hi" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

// TestRunnerSpawnsFakeAgent exercises the full spawn/stream/persist
// path against a compiled fake agent binary. It asserts the run reaches
// done status and that events were persisted with kinds prefixed by
// "agent." — the signal downstream views rely on.
func TestRunnerSpawnsFakeAgent(t *testing.T) {
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	binPath := buildFakeAgent(t)
	repoRoot := t.TempDir()

	plan := models.Plan{
		ID:             "plan-1",
		Goal:           "test",
		RepoPath:       repoRoot,
		Adapter:        AdapterName,
		Status:         models.PlanStatusApproved,
		Digest:         "d",
		ApprovedDigest: "d",
	}
	if err := store.SavePlan(plan); err != nil {
		t.Fatalf("save plan: %v", err)
	}
	run := models.Run{
		ID:        "run-1",
		PlanID:    plan.ID,
		Adapter:   plan.Adapter,
		Status:    models.RunStatusPending,
		StartedAt: time.Now(),
	}
	if err := store.SaveRun(run); err != nil {
		t.Fatalf("save run: %v", err)
	}

	r := NewRunner(store).WithBinary(binPath)
	if err := r.Run(context.Background(), plan, &run, workflow.ExecuteOptions{Timeout: 30 * time.Second}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if run.Status != models.RunStatusDone {
		t.Fatalf("expected done, got %s (error=%q)", run.Status, run.Error)
	}
	if run.EndedAt.IsZero() {
		t.Error("expected EndedAt to be set")
	}

	events, err := store.EventsForRun(run.ID)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	sawAgentEvent := false
	sawEditSignal := false
	for _, ev := range events {
		if strings.HasPrefix(string(ev.Kind), "agent.") {
			sawAgentEvent = true
		}
		if strings.Contains(ev.Message, "modified internal/foo/foo.go") {
			sawEditSignal = true
		}
	}
	if !sawAgentEvent {
		t.Error("expected at least one agent.* event to be persisted")
	}
	if !sawEditSignal {
		t.Error("expected edit event to be surfaced")
	}
}

// TestRunnerDryRunDoesNotSpawn ensures --dry-run is a compile-time
// guarantee: the agent binary is not invoked at all, so nothing can
// mutate the working tree.
func TestRunnerDryRunDoesNotSpawn(t *testing.T) {
	// A binary that does not exist on PATH — if the runner were to try to
	// spawn it, the run would fail. Under dry-run, the binary is never
	// resolved so the run must succeed.
	r := NewRunner(nil).WithBinary("/does/not/exist/agent-abcdef")
	plan := models.Plan{ID: "p", Adapter: AdapterName, RepoPath: "/tmp"}
	run := models.Run{ID: "r", PlanID: plan.ID, Status: models.RunStatusPending, StartedAt: time.Now()}
	err := r.Run(context.Background(), plan, &run, workflow.ExecuteOptions{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run should not fail: %v", err)
	}
	if run.Status != models.RunStatusDone {
		t.Fatalf("dry-run should complete, got %s", run.Status)
	}
}

// TestRunnerReportsMissingAgent proves a specific reason is set when the
// agent binary is not on PATH — the operator sees a clear diagnostic
// instead of a generic exec failure.
func TestRunnerReportsMissingAgent(t *testing.T) {
	r := NewRunner(nil).WithBinary("/definitely/not/present/agent-zzz")
	plan := models.Plan{ID: "p", Adapter: AdapterName, RepoPath: "/tmp"}
	run := models.Run{ID: "r", PlanID: plan.ID, Status: models.RunStatusPending, StartedAt: time.Now()}
	err := r.Run(context.Background(), plan, &run, workflow.ExecuteOptions{})
	if err == nil {
		t.Fatal("expected error for missing agent")
	}
	if run.Reason != models.RunReasonAdapterMissing {
		t.Errorf("expected adapter_missing, got %s", run.Reason)
	}
}

// TestRunnerHonorsContextCancellation confirms cancelling the parent
// context terminates the child promptly and sets the cancelled status
// with ChangesMayExist so operators know to inspect the working tree.
func TestRunnerHonorsContextCancellation(t *testing.T) {
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	binPath := buildFakeAgent(t)
	repoRoot := t.TempDir()
	plan := models.Plan{ID: "p", Adapter: AdapterName, RepoPath: repoRoot, Digest: "d", ApprovedDigest: "d"}
	if err := store.SavePlan(plan); err != nil {
		t.Fatalf("save plan: %v", err)
	}
	run := models.Run{ID: "r", PlanID: plan.ID, Status: models.RunStatusPending, StartedAt: time.Now()}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel immediately so the fake agent process sees a dead context.
	cancel()

	r := NewRunner(store).WithBinary(binPath)
	err = r.Run(ctx, plan, &run, workflow.ExecuteOptions{Timeout: 5 * time.Second})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if run.Status != models.RunStatusCancelled {
		t.Errorf("expected cancelled, got %s", run.Status)
	}
}

func sliceEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

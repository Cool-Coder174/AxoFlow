package db

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/axoflow/axoflow/internal/models"
)

// TestOpenAppliesAllMigrations opens a fresh database and verifies every
// declared migration is recorded exactly once. This is the "greenfield"
// guarantee for new installs.
func TestOpenAppliesAllMigrations(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	rows, err := store.DB().Query(`SELECT version FROM schema_migrations ORDER BY version ASC`)
	if err != nil {
		t.Fatalf("query migrations: %v", err)
	}
	defer rows.Close()

	var applied []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		applied = append(applied, v)
	}

	if len(applied) != len(migrations) {
		t.Fatalf("expected %d migrations applied, got %d (%v)", len(migrations), len(applied), applied)
	}
	for i, m := range migrations {
		if applied[i] != m.version {
			t.Errorf("expected version %d at index %d, got %d", m.version, i, applied[i])
		}
	}
}

// TestOpenIsIdempotent opens the same database twice. The second open
// must be a no-op with respect to schema_migrations — this is what
// prevents duplicate ALTERs from being re-run and breaking.
func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idem.db")

	s1, err := Open(path)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	var count1 int
	if err := s1.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count1); err != nil {
		t.Fatal(err)
	}
	s1.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	defer s2.Close()

	var count2 int
	if err := s2.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count2); err != nil {
		t.Fatal(err)
	}
	if count1 != count2 {
		t.Errorf("migration count changed on reopen: %d → %d", count1, count2)
	}
}

// TestOpenRefusesFutureSchemaVersion simulates a database that was
// written by a newer axoflow binary. The current binary must refuse
// rather than silently rolling forward or downgrading.
func TestOpenRefusesFutureSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "future.db")

	initial, err := Open(path)
	if err != nil {
		t.Fatalf("prep open: %v", err)
	}
	// Inject a fake migration version far beyond anything we ship. We
	// use raw SQL because we're pretending a future binary wrote this
	// row; the current binary must treat it as opaque evidence.
	if _, err := initial.DB().Exec(
		`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
		9999, "future", time.Now(),
	); err != nil {
		t.Fatalf("inject future version: %v", err)
	}
	initial.Close()

	_, err = Open(path)
	if err == nil {
		t.Fatal("expected Open to refuse a database at a newer schema version")
	}
}

// TestPlanRoundTripPreservesApprovalFields is the regression for the
// migration-2 columns: digest, approved_digest, approved_at, repo_head,
// repo_dirty, and target_paths_json must round-trip cleanly, including
// zero-value handling for approved_at (a nullable timestamp).
func TestPlanRoundTripPreservesApprovalFields(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "round.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	approvedAt := time.Now().UTC().Truncate(time.Second)
	original := models.Plan{
		ID:             "plan-abcd",
		Goal:           "add health endpoint",
		Status:         models.PlanStatusApproved,
		Adapter:        "cursor-agent",
		Digest:         "sha256:abc",
		ApprovedDigest: "sha256:abc",
		ApprovedAt:     approvedAt,
		RepoHead:       "deadbeef",
		RepoDirty:      true,
		TargetPaths:    []string{"cmd/api", "internal/health"},
		Steps:          []models.PlanStep{{ID: "s1", Description: "wire route"}},
		CreatedAt:      time.Now(),
	}

	if err := store.SavePlan(original); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := store.GetPlan(original.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}

	if got.Digest != original.Digest || got.ApprovedDigest != original.ApprovedDigest {
		t.Errorf("digest mismatch: got %+v want %+v", got, original)
	}
	if got.RepoHead != original.RepoHead || got.RepoDirty != original.RepoDirty {
		t.Errorf("git snapshot mismatch: got head=%q dirty=%v want head=%q dirty=%v",
			got.RepoHead, got.RepoDirty, original.RepoHead, original.RepoDirty)
	}
	if got.ApprovedAt.IsZero() {
		t.Fatal("ApprovedAt lost on round-trip")
	}
	if !got.ApprovedAt.Equal(approvedAt) {
		t.Errorf("ApprovedAt mismatch: got %v want %v", got.ApprovedAt, approvedAt)
	}
	if len(got.TargetPaths) != 2 || got.TargetPaths[0] != "cmd/api" || got.TargetPaths[1] != "internal/health" {
		t.Errorf("TargetPaths mismatch: got %v", got.TargetPaths)
	}
}

// TestRunRoundTripPreservesReasonAndChangesFlag locks in the columns
// added by migration 2 that let the runner distinguish "clean cancel"
// from "aborted with partial edits". Losing this distinction is the
// safety regression we most want to catch.
func TestRunRoundTripPreservesReasonAndChangesFlag(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "runs.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer store.Close()

	run := models.Run{
		ID:              "run-9999",
		PlanID:          "plan-abcd",
		Adapter:         "cursor-agent",
		Status:          models.RunStatusAborted,
		Reason:          models.RunReasonAdapterFailed,
		ChangesMayExist: true,
		StartedAt:       time.Now(),
		EndedAt:         time.Now(),
	}
	if err := store.SaveRun(run); err != nil {
		t.Fatalf("save run: %v", err)
	}

	got, err := store.GetRun(run.ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}

	if got.Reason != run.Reason {
		t.Errorf("Reason mismatch: got %q want %q", got.Reason, run.Reason)
	}
	if got.ChangesMayExist != run.ChangesMayExist {
		t.Errorf("ChangesMayExist mismatch: got %v want %v", got.ChangesMayExist, run.ChangesMayExist)
	}
	if got.Status != run.Status {
		t.Errorf("Status mismatch: got %q want %q", got.Status, run.Status)
	}
}

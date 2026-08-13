package planner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
)

// seedGoFixture creates a minimal Go module tree at t.TempDir and returns
// its path. It is deterministic so plans generated against it can be
// compared across runs.
func seedGoFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		abs := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	write("go.mod", "module example.com/svc\n\ngo 1.22\n")
	write("main.go", "package main\nfunc main() {}\n")
	write("internal/auth/auth.go", "package auth\n")
	write("internal/billing/billing.go", "package billing\n")
	return dir
}

// TestPlanIsDeterministic proves that identical inputs produce identical
// plan targets, adapter, and step titles. This underpins the ability to
// detect tampering via digest comparison.
func TestPlanIsDeterministic(t *testing.T) {
	dir := seedGoFixture(t)
	profile, err := repo.Scan(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	g := graph.NewBuilder(dir).Build()
	profile.ModuleCount = len(g.Modules)

	planner := New(adapters.DefaultRegistry())
	input := PlanInput{
		Goal:          "improve auth",
		Profile:       profile,
		Graph:         &g,
		PolicyRequire: true,
	}
	p1 := planner.CreatePlanWithContext(input)
	p2 := planner.CreatePlanWithContext(input)

	if len(p1.Steps) != len(p2.Steps) {
		t.Fatalf("step count differs: %d vs %d", len(p1.Steps), len(p2.Steps))
	}
	for i := range p1.Steps {
		if p1.Steps[i].Title != p2.Steps[i].Title {
			t.Errorf("step %d title differs: %q vs %q", i, p1.Steps[i].Title, p2.Steps[i].Title)
		}
		if p1.Steps[i].TargetPath != p2.Steps[i].TargetPath {
			t.Errorf("step %d target path differs: %q vs %q", i, p1.Steps[i].TargetPath, p2.Steps[i].TargetPath)
		}
	}
	if p1.Adapter != p2.Adapter {
		t.Errorf("adapter differs: %q vs %q", p1.Adapter, p2.Adapter)
	}
	if !sliceEqual(p1.TargetModules, p2.TargetModules) {
		t.Errorf("target modules differ: %v vs %v", p1.TargetModules, p2.TargetModules)
	}
	if !sliceEqual(p1.TargetPaths, p2.TargetPaths) {
		t.Errorf("target paths differ: %v vs %v", p1.TargetPaths, p2.TargetPaths)
	}
}

// TestPlanTargetsAreRepoRelative proves the planner produces repo-relative
// module paths in TargetPaths (never absolute, never escaping the root).
func TestPlanTargetsAreRepoRelative(t *testing.T) {
	dir := seedGoFixture(t)
	profile, _ := repo.Scan(dir)
	g := graph.NewBuilder(dir).Build()
	p := New(adapters.DefaultRegistry()).CreatePlanWithContext(PlanInput{
		Goal:    "refactor billing",
		Profile: profile,
		Graph:   &g,
	})
	for _, tp := range p.TargetPaths {
		if filepath.IsAbs(tp) {
			t.Errorf("target path is absolute: %q", tp)
		}
		if tp == ".." || len(tp) >= 2 && tp[:2] == ".." {
			t.Errorf("target path escapes root: %q", tp)
		}
	}
}

// TestPlanHasStableStatusAndAdapter sanity-checks that a plan is in draft
// status when produced by the raw planner and carries an adapter name.
// The workflow service later promotes it to ready and computes the digest.
func TestPlanHasStableStatusAndAdapter(t *testing.T) {
	profile := models.RepoProfile{Path: "/tmp/x", Name: "x", Languages: []string{"Go"}}
	p := New(adapters.DefaultRegistry()).CreatePlanWithContext(PlanInput{Goal: "test", Profile: profile})
	if p.Status != models.PlanStatusDraft {
		t.Errorf("expected draft, got %s", p.Status)
	}
	if p.Adapter == "" {
		t.Error("expected adapter to be set")
	}
}

func sliceEqual(a, b []string) bool {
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

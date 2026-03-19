package synthesis

import (
	"strings"
	"testing"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/domains"
)

func TestSingleModuleSummary(t *testing.T) {
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "myapp", Path: ".", Ecosystem: models.EcosystemGo, Role: "root module"},
		},
	}
	profile := models.RepoProfile{
		BuildCmd: "go build ./...",
		TestCmd:  "go test ./...",
	}

	synth := New()
	summary := synth.Synthesize(g, profile, nil)

	if summary.RepoShape != "single-module" {
		t.Errorf("expected single-module shape, got %q", summary.RepoShape)
	}
	if !strings.Contains(summary.Overview, "Single") {
		t.Errorf("expected 'Single' in overview, got %q", summary.Overview)
	}
	if len(summary.Workflow) < 2 {
		t.Errorf("expected at least 2 workflow items, got %d", len(summary.Workflow))
	}
}

func TestMonorepoSummary(t *testing.T) {
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "root", Path: ".", Ecosystem: models.EcosystemNode, IsWorkspace: true, Role: "workspace root"},
			{Name: "benchmark-core", Path: "packages/benchmark-core", Ecosystem: models.EcosystemNode, Role: "library", Dependents: []string{"packages/benchmark-runner", "packages/benchmark-ui"}},
			{Name: "benchmark-runner", Path: "packages/benchmark-runner", Ecosystem: models.EcosystemNode, Role: "library", Dependencies: []string{"packages/benchmark-core"}},
			{Name: "benchmark-ui", Path: "packages/benchmark-ui", Ecosystem: models.EcosystemNode, Role: "web frontend", Dependencies: []string{"packages/benchmark-core"}},
			{Name: "telemetry-core", Path: "packages/telemetry-core", Ecosystem: models.EcosystemNode, Role: "library", Dependents: []string{"packages/telemetry-api", "packages/telemetry-dash"}},
			{Name: "telemetry-api", Path: "packages/telemetry-api", Ecosystem: models.EcosystemNode, Role: "API service", Dependencies: []string{"packages/telemetry-core"}},
			{Name: "telemetry-dash", Path: "packages/telemetry-dash", Ecosystem: models.EcosystemNode, Role: "web frontend", Dependencies: []string{"packages/telemetry-core"}},
		},
		Edges: []models.DependencyEdge{
			{From: "packages/benchmark-runner", To: "packages/benchmark-core", IsLocal: true},
			{From: "packages/benchmark-ui", To: "packages/benchmark-core", IsLocal: true},
			{From: "packages/telemetry-api", To: "packages/telemetry-core", IsLocal: true},
			{From: "packages/telemetry-dash", To: "packages/telemetry-core", IsLocal: true},
		},
	}
	profile := models.RepoProfile{
		IsMonorepo: true,
	}

	domainResults := map[string][]domains.ScoredKeyword{
		"packages/benchmark-core":   {{Normalized: "benchmark", Score: 8.0}},
		"packages/benchmark-runner": {{Normalized: "benchmark", Score: 7.5}},
		"packages/benchmark-ui":     {{Normalized: "benchmark", Score: 6.0}},
		"packages/telemetry-core":   {{Normalized: "telemetry", Score: 8.0}},
		"packages/telemetry-api":    {{Normalized: "telemetry", Score: 7.0}},
		"packages/telemetry-dash":   {{Normalized: "telemetry", Score: 6.5}},
	}

	synth := New()
	summary := synth.Synthesize(g, profile, domainResults)

	if summary.RepoShape != "monorepo" {
		t.Errorf("expected monorepo shape, got %q", summary.RepoShape)
	}

	if len(summary.SharedLayers) < 2 {
		t.Errorf("expected at least 2 shared layers (benchmark-core, telemetry-core), got %d", len(summary.SharedLayers))
	}

	if len(summary.DomainClusters) < 2 {
		t.Errorf("expected at least 2 domain clusters, got %d", len(summary.DomainClusters))
	}

	hasBenchmarkCluster := false
	hasTelemetryCluster := false
	for _, c := range summary.DomainClusters {
		if c.Domain == "benchmark" {
			hasBenchmarkCluster = true
			if len(c.Modules) < 2 {
				t.Errorf("benchmark cluster should have at least 2 modules, got %d", len(c.Modules))
			}
		}
		if c.Domain == "telemetry" {
			hasTelemetryCluster = true
		}
	}
	if !hasBenchmarkCluster {
		t.Error("expected benchmark domain cluster")
	}
	if !hasTelemetryCluster {
		t.Error("expected telemetry domain cluster")
	}

	if len(summary.Evidence) < 3 {
		t.Errorf("expected at least 3 evidence items, got %d", len(summary.Evidence))
	}

	formatted := summary.Format()
	if formatted == "" {
		t.Error("formatted output should not be empty")
	}
	if !strings.Contains(formatted, "Monorepo") {
		t.Errorf("formatted output should mention monorepo shape")
	}
}

func TestPolyglotWorkspace(t *testing.T) {
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "backend", Path: "backend", Ecosystem: models.EcosystemGo, Role: "API service"},
			{Name: "frontend", Path: "frontend", Ecosystem: models.EcosystemTypeScript, Role: "web frontend"},
			{Name: "cli", Path: "tools/cli", Ecosystem: models.EcosystemRust, Role: "CLI application"},
		},
	}
	profile := models.RepoProfile{}

	synth := New()
	summary := synth.Synthesize(g, profile, nil)

	if summary.RepoShape != "polyglot-workspace" {
		t.Errorf("expected polyglot-workspace shape, got %q", summary.RepoShape)
	}
	if len(summary.Ecosystems) != 3 {
		t.Errorf("expected 3 ecosystems, got %d", len(summary.Ecosystems))
	}
}

func TestAmbiguityDetection(t *testing.T) {
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "orphan-a", Path: "a", Ecosystem: models.EcosystemGo, Role: "library"},
			{Name: "orphan-b", Path: "b", Ecosystem: models.EcosystemGo, Role: "library"},
			{Name: "orphan-c", Path: "c", Ecosystem: models.EcosystemGo, Role: "library"},
			{Name: "orphan-d", Path: "d", Ecosystem: models.EcosystemGo, Role: "library"},
			{Name: "orphan-e", Path: "e", Ecosystem: models.EcosystemGo, Role: "library"},
			{Name: "orphan-f", Path: "f", Ecosystem: models.EcosystemGo, Role: "library"},
		},
	}
	profile := models.RepoProfile{}

	synth := New()
	summary := synth.Synthesize(g, profile, nil)

	if len(summary.Ambiguities) == 0 {
		t.Error("expected ambiguity notes for isolated modules with no dependencies")
	}
}

func TestFormatOutput(t *testing.T) {
	summary := &ArchitectureSummary{
		Overview:  "Test repo",
		RepoShape: "workspace",
		Ecosystems: []EcosystemInfo{
			{Name: "go", Count: 3},
		},
		KeyModules: []ModuleRole{
			{Name: "core", Role: "shared library", Dependents: 5},
		},
		SharedLayers:   []string{"core (shared library, 5 dependents)"},
		DomainClusters: []DomainCluster{{Domain: "auth", Modules: []string{"auth-core", "auth-api"}, Score: 15.0}},
		Workflow:       []string{"Build: go build ./..."},
		Evidence:       []string{"core is a shared dependency hub"},
	}

	output := summary.Format()
	if !strings.Contains(output, "Overview") {
		t.Error("missing Overview section")
	}
	if !strings.Contains(output, "Key Modules") {
		t.Error("missing Key Modules section")
	}
	if !strings.Contains(output, "Domain Clusters") {
		t.Error("missing Domain Clusters section")
	}
	if !strings.Contains(output, "Evidence") {
		t.Error("missing Evidence section")
	}
}

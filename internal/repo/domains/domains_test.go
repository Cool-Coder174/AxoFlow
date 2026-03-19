package domains

import (
	"testing"

	"github.com/axoflow/axoflow/internal/models"
)

func TestSplitIdentifier(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"foo-bar-baz", 3},
		{"foo_bar_baz", 3},
		{"packages/benchmark-core", 3},
		{"@scope/my-package", 3},
		{"camelCaseWord", 3},
	}
	for _, tt := range tests {
		got := splitIdentifier(tt.input)
		if len(got) < tt.want {
			t.Errorf("splitIdentifier(%q) got %d tokens %v, want at least %d", tt.input, len(got), got, tt.want)
		}
	}
}

func TestSplitCamelCase(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"camelCase", []string{"camel", "Case"}},
		{"PascalCase", []string{"Pascal", "Case"}},
		{"HTMLParser", []string{"HTML", "Parser"}},
		{"simple", []string{"simple"}},
	}
	for _, tt := range tests {
		got := splitCamelCase(tt.input)
		if len(got) != len(tt.want) {
			t.Errorf("splitCamelCase(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestSimpleStem(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"running", "runn"},
		{"benchmarks", "benchmark"},
		{"services", "servic"},
		{"auth", "auth"},
		{"telemetry", "telemetry"},
	}
	for _, tt := range tests {
		got := simpleStem(tt.input)
		if got != tt.want {
			t.Errorf("simpleStem(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestTokenize(t *testing.T) {
	e := NewExtractor()
	tokens := e.tokenize("BenchmarkRunner")
	found := false
	for _, tok := range tokens {
		if tok == "benchmark" || tok == "runner" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected benchmark or runner in tokens from BenchmarkRunner, got %v", tokens)
	}

	tokens = e.tokenize("telemetry-config")
	hasTelemetry := false
	for _, tok := range tokens {
		if tok == "telemetry" {
			hasTelemetry = true
		}
	}
	if !hasTelemetry {
		t.Errorf("expected telemetry in tokens from telemetry-config, got %v", tokens)
	}
}

func TestStopwordFiltering(t *testing.T) {
	e := NewExtractor()
	tokens := e.tokenize("the main internal test utils")
	for _, tok := range tokens {
		if tok == "main" || tok == "internal" || tok == "test" || tok == "utils" {
			t.Errorf("stopword %q should have been filtered", tok)
		}
	}
}

func TestExtractMultiModule(t *testing.T) {
	e := NewExtractor()
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "benchmark-core", Path: "packages/benchmark-core"},
			{Name: "benchmark-runner", Path: "packages/benchmark-runner", Dependencies: []string{"packages/benchmark-core"}},
			{Name: "telemetry-lib", Path: "packages/telemetry-lib"},
		},
		Edges: []models.DependencyEdge{
			{From: "packages/benchmark-runner", To: "packages/benchmark-core", IsLocal: true},
		},
	}

	symbols := map[string][]string{
		"packages/benchmark-core":   {"BenchmarkSuite", "RunBenchmark", "BenchmarkResult"},
		"packages/benchmark-runner": {"RunAllBenchmarks", "BenchmarkConfig"},
		"packages/telemetry-lib":    {"TelemetryClient", "SendMetrics"},
	}
	imports := map[string][]string{}

	result := e.Extract(g, symbols, imports)

	coreKws := result["packages/benchmark-core"]
	hasBenchmark := false
	for _, kw := range coreKws {
		if kw.Normalized == "benchmark" {
			hasBenchmark = true
			if kw.Evidence < 2 {
				t.Errorf("benchmark keyword should have multiple evidence signals, got %d", kw.Evidence)
			}
			if len(kw.Sources) < 2 {
				t.Errorf("benchmark keyword should have multiple sources, got %v", kw.Sources)
			}
		}
	}
	if !hasBenchmark {
		t.Error("expected 'benchmark' keyword for benchmark-core module")
	}

	telemetryKws := result["packages/telemetry-lib"]
	hasTelemetry := false
	for _, kw := range telemetryKws {
		if kw.Normalized == "telemetry" {
			hasTelemetry = true
		}
	}
	if !hasTelemetry {
		t.Error("expected 'telemetry' keyword for telemetry-lib module")
	}
}

func TestGraphBoost(t *testing.T) {
	e := NewExtractor()
	g := models.ModuleGraph{
		Modules: []models.ModuleNode{
			{Name: "auth-core", Path: "auth-core", Dependents: []string{"auth-api"}},
			{Name: "auth-api", Path: "auth-api", Dependencies: []string{"auth-core"}},
		},
		Edges: []models.DependencyEdge{
			{From: "auth-api", To: "auth-core", IsLocal: true},
		},
	}

	result := e.Extract(g, map[string][]string{}, map[string][]string{})

	for _, kw := range result["auth-core"] {
		if kw.Normalized == "auth" {
			hasGraphSource := false
			for _, src := range kw.Sources {
				if src == "graph" {
					hasGraphSource = true
				}
			}
			if !hasGraphSource {
				t.Error("auth keyword in auth-core should have graph boost from auth-api dependency")
			}
		}
	}
}

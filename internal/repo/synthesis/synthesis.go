package synthesis

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/domains"
)

// ArchitectureSummary is the structured output of evidence-based architecture analysis.
type ArchitectureSummary struct {
	Overview       string
	RepoShape      string
	Ecosystems     []EcosystemInfo
	KeyModules     []ModuleRole
	SharedLayers   []string
	DomainClusters []DomainCluster
	Boundaries     []string
	Workflow       []string
	Ambiguities    []string
	Evidence       []string
}

type EcosystemInfo struct {
	Name  string
	Count int
}

type ModuleRole struct {
	Name        string
	Role        string
	Dependents  int
	DomainHints []string
}

type DomainCluster struct {
	Domain  string
	Modules []string
	Score   float64
}

// Synthesizer generates evidence-based architecture summaries.
type Synthesizer struct{}

func New() *Synthesizer { return &Synthesizer{} }

// Synthesize analyzes the module graph, profile, and domain evidence to produce
// a structured architecture summary.
func (s *Synthesizer) Synthesize(
	g models.ModuleGraph,
	profile models.RepoProfile,
	domainResults map[string][]domains.ScoredKeyword,
) *ArchitectureSummary {
	summary := &ArchitectureSummary{}

	s.analyzeEcosystems(g, summary)
	s.analyzeShape(g, profile, summary)
	s.analyzeKeyModules(g, domainResults, summary)
	s.analyzeSharedLayers(g, summary)
	s.analyzeDomainClusters(g, domainResults, summary)
	s.analyzeBoundaries(g, summary)
	s.analyzeWorkflow(profile, g, summary)
	s.analyzeAmbiguities(g, domainResults, summary)
	s.buildOverview(g, profile, summary)

	return summary
}

func (s *Synthesizer) analyzeEcosystems(g models.ModuleGraph, out *ArchitectureSummary) {
	counts := make(map[models.Ecosystem]int)
	for _, m := range g.Modules {
		counts[m.Ecosystem]++
	}
	for eco, count := range counts {
		out.Ecosystems = append(out.Ecosystems, EcosystemInfo{Name: string(eco), Count: count})
	}
	sort.Slice(out.Ecosystems, func(i, j int) bool {
		return out.Ecosystems[i].Count > out.Ecosystems[j].Count
	})
}

func (s *Synthesizer) analyzeShape(g models.ModuleGraph, profile models.RepoProfile, out *ArchitectureSummary) {
	moduleCount := len(g.Modules)
	ecoCount := len(out.Ecosystems)
	hasWorkspace := false
	for _, m := range g.Modules {
		if m.IsWorkspace {
			hasWorkspace = true
			break
		}
	}

	localEdges := 0
	for _, e := range g.Edges {
		if e.IsLocal {
			localEdges++
		}
	}

	switch {
	case moduleCount == 1:
		out.RepoShape = "single-module"
		out.Evidence = append(out.Evidence, "Only one module detected")
	case profile.IsMonorepo || (hasWorkspace && moduleCount > 3):
		out.RepoShape = "monorepo"
		out.Evidence = append(out.Evidence, fmt.Sprintf("Workspace root with %d modules", moduleCount))
	case ecoCount > 1:
		out.RepoShape = "polyglot-workspace"
		out.Evidence = append(out.Evidence, fmt.Sprintf("%d ecosystems detected across %d modules", ecoCount, moduleCount))
	case hasWorkspace:
		out.RepoShape = "workspace"
		out.Evidence = append(out.Evidence, fmt.Sprintf("Workspace with %d modules and %d local edges", moduleCount, localEdges))
	case moduleCount > 1 && localEdges > 0:
		out.RepoShape = "multi-module"
		out.Evidence = append(out.Evidence, fmt.Sprintf("%d modules with %d inter-module dependencies", moduleCount, localEdges))
	default:
		out.RepoShape = "multi-module"
		out.Evidence = append(out.Evidence, fmt.Sprintf("%d independent modules", moduleCount))
	}
}

func (s *Synthesizer) analyzeKeyModules(g models.ModuleGraph, domainResults map[string][]domains.ScoredKeyword, out *ArchitectureSummary) {
	for _, m := range g.Modules {
		if m.Role == "" || m.Role == "library" {
			if len(m.Dependents) < 1 {
				continue
			}
		}

		var domainHints []string
		if kws, ok := domainResults[m.Path]; ok {
			for i, kw := range kws {
				if i >= 3 {
					break
				}
				domainHints = append(domainHints, kw.Normalized)
			}
		}

		out.KeyModules = append(out.KeyModules, ModuleRole{
			Name:        m.Name,
			Role:        m.Role,
			Dependents:  len(m.Dependents),
			DomainHints: domainHints,
		})
	}

	sort.Slice(out.KeyModules, func(i, j int) bool {
		if out.KeyModules[i].Dependents != out.KeyModules[j].Dependents {
			return out.KeyModules[i].Dependents > out.KeyModules[j].Dependents
		}
		return out.KeyModules[i].Name < out.KeyModules[j].Name
	})

	limit := 12
	if len(out.KeyModules) > limit {
		out.KeyModules = out.KeyModules[:limit]
	}
}

func (s *Synthesizer) analyzeSharedLayers(g models.ModuleGraph, out *ArchitectureSummary) {
	for _, m := range g.Modules {
		if len(m.Dependents) >= 2 {
			label := fmt.Sprintf("%s (%s, %d dependents)", m.Name, m.Role, len(m.Dependents))
			out.SharedLayers = append(out.SharedLayers, label)

			if len(m.Dependents) >= 3 {
				depNames := strings.Join(m.Dependents, ", ")
				out.Evidence = append(out.Evidence, fmt.Sprintf("%s is a shared dependency hub used by: %s", m.Name, depNames))
			}
		}
	}
}

func (s *Synthesizer) analyzeDomainClusters(g models.ModuleGraph, domainResults map[string][]domains.ScoredKeyword, out *ArchitectureSummary) {
	domainModules := make(map[string][]string)
	domainScores := make(map[string]float64)

	for _, m := range g.Modules {
		if kws, ok := domainResults[m.Path]; ok {
			for _, kw := range kws {
				if kw.Score >= 2.0 {
					domainModules[kw.Normalized] = append(domainModules[kw.Normalized], m.Name)
					domainScores[kw.Normalized] += kw.Score
				}
			}
		}
	}

	for domain, modules := range domainModules {
		if len(modules) < 2 {
			continue
		}
		out.DomainClusters = append(out.DomainClusters, DomainCluster{
			Domain:  domain,
			Modules: modules,
			Score:   math.Round(domainScores[domain]*100) / 100,
		})
	}

	sort.Slice(out.DomainClusters, func(i, j int) bool {
		return out.DomainClusters[i].Score > out.DomainClusters[j].Score
	})

	for _, cluster := range out.DomainClusters {
		out.Evidence = append(out.Evidence,
			fmt.Sprintf("Domain '%s' spans %d modules: %s (score %.1f)",
				cluster.Domain, len(cluster.Modules), strings.Join(cluster.Modules, ", "), cluster.Score))
	}
}

func (s *Synthesizer) analyzeBoundaries(g models.ModuleGraph, out *ArchitectureSummary) {
	if len(out.Ecosystems) > 1 {
		ecoModules := make(map[string][]string)
		for _, m := range g.Modules {
			ecoModules[string(m.Ecosystem)] = append(ecoModules[string(m.Ecosystem)], m.Name)
		}
		for eco, mods := range ecoModules {
			if len(mods) > 0 {
				out.Boundaries = append(out.Boundaries,
					fmt.Sprintf("%s boundary: %s", eco, strings.Join(mods, ", ")))
			}
		}
	}

	for _, e := range g.Edges {
		if !e.IsLocal {
			continue
		}
		fromMod := g.FindByPath(e.From)
		toMod := g.FindByPath(e.To)
		if fromMod != nil && toMod != nil && fromMod.Ecosystem != toMod.Ecosystem {
			out.Boundaries = append(out.Boundaries,
				fmt.Sprintf("Cross-ecosystem edge: %s (%s) -> %s (%s)",
					fromMod.Name, fromMod.Ecosystem, toMod.Name, toMod.Ecosystem))
		}
	}
}

func (s *Synthesizer) analyzeWorkflow(profile models.RepoProfile, g models.ModuleGraph, out *ArchitectureSummary) {
	if profile.BuildCmd != "" {
		out.Workflow = append(out.Workflow, "Build: "+profile.BuildCmd)
	}
	if profile.TestCmd != "" {
		out.Workflow = append(out.Workflow, "Test: "+profile.TestCmd)
	}
	if profile.LintCmd != "" {
		out.Workflow = append(out.Workflow, "Lint: "+profile.LintCmd)
	}
	if profile.DevCmd != "" {
		out.Workflow = append(out.Workflow, "Dev: "+profile.DevCmd)
	}
	if profile.PackageManager != "" {
		out.Workflow = append(out.Workflow, "Package manager: "+profile.PackageManager)
	}

	hasTests := false
	for _, m := range g.Modules {
		if m.TestCmd != "" {
			hasTests = true
			break
		}
	}
	if hasTests {
		out.Workflow = append(out.Workflow, "Module-level test commands available")
	}
}

func (s *Synthesizer) analyzeAmbiguities(g models.ModuleGraph, domainResults map[string][]domains.ScoredKeyword, out *ArchitectureSummary) {
	for _, m := range g.Modules {
		if m.Role == "" || m.Role == "library" {
			if len(m.Dependencies) == 0 && len(m.Dependents) == 0 {
				out.Ambiguities = append(out.Ambiguities,
					fmt.Sprintf("%s has no local dependencies or dependents; its role is unclear", m.Name))
			}
		}
	}

	orphanEcos := make(map[string]int)
	for _, eco := range out.Ecosystems {
		if eco.Count == 1 {
			orphanEcos[eco.Name] = eco.Count
		}
	}
	for eco := range orphanEcos {
		out.Ambiguities = append(out.Ambiguities,
			fmt.Sprintf("Only one %s module detected; ecosystem integration unclear", eco))
	}

	if len(g.Modules) > 5 && len(g.Edges) == 0 {
		out.Ambiguities = append(out.Ambiguities,
			"No inter-module dependencies detected despite multiple modules; dependency resolution may be incomplete")
	}
}

func (s *Synthesizer) buildOverview(g models.ModuleGraph, profile models.RepoProfile, out *ArchitectureSummary) {
	var parts []string

	switch out.RepoShape {
	case "single-module":
		parts = append(parts, fmt.Sprintf("Single %s module", out.Ecosystems[0].Name))
	case "monorepo":
		parts = append(parts, fmt.Sprintf("Monorepo with %d modules", len(g.Modules)))
	case "polyglot-workspace":
		var ecoNames []string
		for _, e := range out.Ecosystems {
			ecoNames = append(ecoNames, e.Name)
		}
		parts = append(parts, fmt.Sprintf("Polyglot workspace (%s)", strings.Join(ecoNames, ", ")))
	case "workspace":
		parts = append(parts, fmt.Sprintf("Workspace with %d modules", len(g.Modules)))
	default:
		parts = append(parts, fmt.Sprintf("%d modules", len(g.Modules)))
	}

	if len(out.SharedLayers) > 0 {
		parts = append(parts, fmt.Sprintf("%d shared layers", len(out.SharedLayers)))
	}
	if len(out.DomainClusters) > 0 {
		var domainNames []string
		for _, c := range out.DomainClusters {
			domainNames = append(domainNames, c.Domain)
			if len(domainNames) >= 4 {
				break
			}
		}
		parts = append(parts, fmt.Sprintf("domains: %s", strings.Join(domainNames, ", ")))
	}

	out.Overview = strings.Join(parts, "; ")
}

// Format renders the architecture summary as a readable text block.
func (a *ArchitectureSummary) Format() string {
	var b strings.Builder

	if a.Overview != "" {
		b.WriteString("Overview: " + a.Overview + "\n")
	}
	if a.RepoShape != "" {
		b.WriteString("Shape: " + a.RepoShape + "\n")
	}

	if len(a.Ecosystems) > 0 {
		b.WriteString("\nEcosystems:\n")
		for _, e := range a.Ecosystems {
			b.WriteString(fmt.Sprintf("  %s: %d modules\n", e.Name, e.Count))
		}
	}

	if len(a.KeyModules) > 0 {
		b.WriteString("\nKey Modules:\n")
		for _, m := range a.KeyModules {
			line := fmt.Sprintf("  %s [%s]", m.Name, m.Role)
			if m.Dependents > 0 {
				line += fmt.Sprintf(" (%d dependents)", m.Dependents)
			}
			if len(m.DomainHints) > 0 {
				line += fmt.Sprintf(" domains: %s", strings.Join(m.DomainHints, ", "))
			}
			b.WriteString(line + "\n")
		}
	}

	if len(a.SharedLayers) > 0 {
		b.WriteString("\nShared Layers:\n")
		for _, layer := range a.SharedLayers {
			b.WriteString("  " + layer + "\n")
		}
	}

	if len(a.DomainClusters) > 0 {
		b.WriteString("\nDomain Clusters:\n")
		for _, c := range a.DomainClusters {
			b.WriteString(fmt.Sprintf("  %s: %s (score %.1f)\n", c.Domain, strings.Join(c.Modules, ", "), c.Score))
		}
	}

	if len(a.Boundaries) > 0 {
		b.WriteString("\nBoundaries:\n")
		for _, bd := range a.Boundaries {
			b.WriteString("  " + bd + "\n")
		}
	}

	if len(a.Workflow) > 0 {
		b.WriteString("\nWorkflow:\n")
		for _, w := range a.Workflow {
			b.WriteString("  " + w + "\n")
		}
	}

	if len(a.Ambiguities) > 0 {
		b.WriteString("\nAmbiguities:\n")
		for _, n := range a.Ambiguities {
			b.WriteString("  " + n + "\n")
		}
	}

	if len(a.Evidence) > 0 {
		b.WriteString("\nEvidence:\n")
		for _, e := range a.Evidence {
			b.WriteString("  " + e + "\n")
		}
	}

	return b.String()
}

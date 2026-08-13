package graph

import (
	"sort"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/manifests"
)

// Limits bounds the scanner's resource usage. Zero values mean no limit
// for that dimension. Sensible defaults are applied by NewBuilder.
type Limits struct {
	MaxModules int
	MaxEdges   int
}

// DefaultLimits are the caps enforced when a caller does not customize
// them. Matches the MVP envelope (up to 20,000 files, ~2 GB tree) with
// generous module/edge headroom.
func DefaultLimits() Limits {
	return Limits{MaxModules: 5000, MaxEdges: 20000}
}

type Builder struct {
	repoRoot string
	scanners []manifests.ManifestScanner
	limits   Limits
}

func NewBuilder(repoRoot string) *Builder {
	return &Builder{
		repoRoot: repoRoot,
		scanners: manifests.AllScanners(),
		limits:   DefaultLimits(),
	}
}

// WithLimits returns a builder that enforces the given resource caps.
func (b *Builder) WithLimits(l Limits) *Builder {
	b.limits = l
	return b
}

// Build produces a deterministic module graph for the repository rooted
// at b.repoRoot. Modules are sorted by (Path, Name), edges by
// (From, To, Kind), and dependency slices are stable across invocations
// so the plan digest is reproducible.
func (b *Builder) Build() models.ModuleGraph {
	g := models.ModuleGraph{
		RepoPath: b.repoRoot,
		ScanTime: time.Now(),
	}

	for _, scanner := range b.scanners {
		modules, edges := scanner.DetectModules(b.repoRoot)
		if b.limits.MaxModules > 0 && len(g.Modules)+len(modules) > b.limits.MaxModules {
			remaining := b.limits.MaxModules - len(g.Modules)
			if remaining < 0 {
				remaining = 0
			}
			modules = modules[:remaining]
		}
		if b.limits.MaxEdges > 0 && len(g.Edges)+len(edges) > b.limits.MaxEdges {
			remaining := b.limits.MaxEdges - len(g.Edges)
			if remaining < 0 {
				remaining = 0
			}
			edges = edges[:remaining]
		}
		g.Modules = append(g.Modules, modules...)
		g.Edges = append(g.Edges, edges...)
	}

	b.extractDomainKeywords(&g)
	b.inferRoles(&g)
	b.populateDependencies(&g)
	b.computeDependents(&g)
	b.detectDuplicateDomains(&g)
	b.inferSharedModules(&g)
	b.sortGraph(&g)

	return g
}

// sortGraph enforces a stable order over the graph so plan digests are
// reproducible across scans and across operating systems. filepath.Walk
// order is not guaranteed to match on Windows vs POSIX filesystems.
func (b *Builder) sortGraph(g *models.ModuleGraph) {
	sort.SliceStable(g.Modules, func(i, j int) bool {
		if g.Modules[i].Path != g.Modules[j].Path {
			return g.Modules[i].Path < g.Modules[j].Path
		}
		return g.Modules[i].Name < g.Modules[j].Name
	})
	sort.SliceStable(g.Edges, func(i, j int) bool {
		if g.Edges[i].From != g.Edges[j].From {
			return g.Edges[i].From < g.Edges[j].From
		}
		if g.Edges[i].To != g.Edges[j].To {
			return g.Edges[i].To < g.Edges[j].To
		}
		return g.Edges[i].Kind < g.Edges[j].Kind
	})
	for i := range g.Modules {
		sort.Strings(g.Modules[i].Dependencies)
		sort.Strings(g.Modules[i].Dependents)
		sort.Strings(g.Modules[i].Tags)
		sort.Strings(g.Modules[i].DomainKeywords)
	}
}

func (b *Builder) extractDomainKeywords(g *models.ModuleGraph) {
	for i := range g.Modules {
		m := &g.Modules[i]
		m.DomainKeywords = ExtractDomainKeywords(m.Name, m.Path)
	}
}

func ExtractDomainKeywords(name, path string) []string {
	combined := strings.ToLower(name + " " + path)
	for _, sep := range []string{"/", "-", "_", ".", "@"} {
		combined = strings.ReplaceAll(combined, sep, " ")
	}
	noise := map[string]bool{
		"the": true, "a": true, "an": true, "app": true,
		"pkg": true, "lib": true, "src": true, "main": true,
		"core": true, "internal": true, "packages": true,
		"cmd": true, "bin": true, "tools": true, "scripts": true,
		"test": true, "tests": true, "spec": true, "specs": true,
	}
	seen := make(map[string]bool)
	var out []string
	for _, w := range strings.Fields(combined) {
		if len(w) > 2 && !noise[w] && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

func (b *Builder) populateDependencies(g *models.ModuleGraph) {
	depMap := make(map[string][]string)
	for _, e := range g.Edges {
		if e.IsLocal {
			depMap[e.From] = append(depMap[e.From], e.To)
		}
	}
	for i := range g.Modules {
		m := &g.Modules[i]
		if deps, ok := depMap[m.Path]; ok {
			m.Dependencies = deps
		}
	}
}

func (b *Builder) inferSharedModules(g *models.ModuleGraph) {
	for i := range g.Modules {
		m := &g.Modules[i]
		if len(m.Dependents) >= 3 && m.Role == "library" {
			m.Role = "shared library"
			if !containsTag(m.Tags, "high-fanin") {
				m.Tags = append(m.Tags, "high-fanin")
			}
		}
	}
}

func (b *Builder) inferRoles(g *models.ModuleGraph) {
	for i := range g.Modules {
		m := &g.Modules[i]
		if m.Role != "" {
			continue
		}
		nameLower := strings.ToLower(m.Name)
		pathLower := strings.ToLower(m.Path)

		switch {
		case strings.Contains(nameLower, "core") || strings.Contains(pathLower, "core"):
			m.Role = "core library"
		case strings.Contains(nameLower, "api") || strings.Contains(pathLower, "api"):
			m.Role = "API service"
		case strings.Contains(nameLower, "web") || strings.Contains(pathLower, "web"):
			m.Role = "web frontend"
		case strings.Contains(nameLower, "cli") || strings.Contains(pathLower, "cmd"):
			m.Role = "CLI application"
		case strings.Contains(nameLower, "test") || strings.Contains(pathLower, "test"):
			m.Role = "test suite"
		case strings.Contains(nameLower, "common") || strings.Contains(nameLower, "shared") || strings.Contains(nameLower, "util"):
			m.Role = "shared utilities"
		case strings.Contains(nameLower, "config"):
			m.Role = "configuration"
		case strings.Contains(nameLower, "model") || strings.Contains(nameLower, "schema"):
			m.Role = "data models"
		case m.Path == ".":
			m.Role = "root module"
		default:
			m.Role = "library"
		}
	}
}

func (b *Builder) computeDependents(g *models.ModuleGraph) {
	dependentMap := make(map[string][]string)
	for _, e := range g.Edges {
		if e.IsLocal {
			dependentMap[e.To] = append(dependentMap[e.To], e.From)
		}
	}
	for i := range g.Modules {
		m := &g.Modules[i]
		if deps, ok := dependentMap[m.Path]; ok {
			m.Dependents = deps
		}
	}
}

func (b *Builder) detectDuplicateDomains(g *models.ModuleGraph) {
	domains := make(map[string][]int)
	for i, m := range g.Modules {
		words := extractDomainWords(m.Name)
		for _, w := range words {
			domains[w] = append(domains[w], i)
		}
	}

	for domain, indices := range domains {
		if len(indices) < 2 {
			continue
		}
		for _, idx := range indices {
			m := &g.Modules[idx]
			tag := "domain:" + domain
			if !containsTag(m.Tags, tag) {
				m.Tags = append(m.Tags, tag)
			}
		}
	}
}

func extractDomainWords(name string) []string {
	name = strings.ToLower(name)
	for _, sep := range []string{"/", "-", "_", "."} {
		name = strings.ReplaceAll(name, sep, " ")
	}
	var words []string
	noise := map[string]bool{
		"the": true, "a": true, "an": true, "app": true,
		"pkg": true, "lib": true, "src": true, "main": true,
		"core": true, "internal": true, "packages": true,
	}
	for _, w := range strings.Fields(name) {
		if len(w) > 2 && !noise[w] {
			words = append(words, w)
		}
	}
	return words
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

func FormatGraph(g models.ModuleGraph) string {
	var b strings.Builder
	b.WriteString("  Module Graph\n")
	b.WriteString("  ────────────\n")
	b.WriteString("  " + g.RepoPath + "\n\n")

	for _, m := range g.Modules {
		icon := "◆"
		if m.IsWorkspace {
			icon = "◈"
		}
		b.WriteString("  " + icon + " " + m.Name + "\n")
		b.WriteString("    path: " + m.Path + "\n")
		b.WriteString("    eco:  " + string(m.Ecosystem) + "\n")
		if m.Role != "" {
			b.WriteString("    role: " + m.Role + "\n")
		}
		if m.Version != "" {
			b.WriteString("    ver:  " + m.Version + "\n")
		}
		if len(m.Dependencies) > 0 {
			b.WriteString("    deps: " + strings.Join(m.Dependencies, ", ") + "\n")
		}
		if len(m.Dependents) > 0 {
			b.WriteString("    used: " + strings.Join(m.Dependents, ", ") + "\n")
		}
		if len(m.Tags) > 0 {
			b.WriteString("    tags: " + strings.Join(m.Tags, ", ") + "\n")
		}
		b.WriteString("\n")
	}

	if len(g.Edges) > 0 {
		b.WriteString("  Edges (" + strings.Repeat("─", 20) + ")\n")
		for _, e := range g.Edges {
			local := ""
			if e.IsLocal {
				local = " (local)"
			}
			b.WriteString("    " + e.From + " → " + e.To + " [" + e.Kind + "]" + local + "\n")
		}
	}

	return b.String()
}

func ScoreModuleRelevance(m models.ModuleNode, keywords []string) int {
	score := 0
	nameLower := strings.ToLower(m.Name)
	pathLower := strings.ToLower(m.Path)
	roleLower := strings.ToLower(m.Role)
	descLower := strings.ToLower(m.Description)

	for _, kw := range keywords {
		kw = strings.ToLower(kw)
		if strings.Contains(nameLower, kw) {
			score += 10
		}
		if strings.Contains(pathLower, kw) {
			score += 5
		}
		if strings.Contains(roleLower, kw) {
			score += 3
		}
		if strings.Contains(descLower, kw) {
			score += 2
		}
		for _, tag := range m.Tags {
			if strings.Contains(strings.ToLower(tag), kw) {
				score += 4
			}
		}
		for _, dk := range m.DomainKeywords {
			if dk == kw {
				score += 8
			}
		}
	}

	if m.IsWorkspace {
		score += 2
	}

	return score
}

type DomainOverlap struct {
	ModuleA  string
	ModuleB  string
	SharedKW []string
}

func DetectDomainOverlaps(g models.ModuleGraph) []DomainOverlap {
	var overlaps []DomainOverlap
	for i := 0; i < len(g.Modules); i++ {
		for j := i + 1; j < len(g.Modules); j++ {
			shared := intersect(g.Modules[i].DomainKeywords, g.Modules[j].DomainKeywords)
			if len(shared) > 0 {
				overlaps = append(overlaps, DomainOverlap{
					ModuleA:  g.Modules[i].Name,
					ModuleB:  g.Modules[j].Name,
					SharedKW: shared,
				})
			}
		}
	}
	return overlaps
}

func intersect(a, b []string) []string {
	set := make(map[string]bool)
	for _, s := range a {
		set[s] = true
	}
	var out []string
	for _, s := range b {
		if set[s] {
			out = append(out, s)
		}
	}
	return out
}

func SummarizeArchitecture(g models.ModuleGraph, _ interface{}) string {
	var b strings.Builder
	ecoCount := make(map[models.Ecosystem]int)
	var roles []string
	for _, m := range g.Modules {
		ecoCount[m.Ecosystem]++
		if m.Role != "" && m.Role != "library" {
			roles = append(roles, m.Name+": "+m.Role)
		}
	}

	b.WriteString("Module structure: ")
	var ecoParts []string
	for eco, count := range ecoCount {
		ecoParts = append(ecoParts, string(eco)+"("+itoa(count)+")")
	}
	b.WriteString(strings.Join(ecoParts, ", "))
	b.WriteString("\n")

	if len(g.Edges) > 0 {
		localCount := 0
		for _, e := range g.Edges {
			if e.IsLocal {
				localCount++
			}
		}
		b.WriteString("Dependencies: " + itoa(localCount) + " local edges\n")
	}

	overlaps := DetectDomainOverlaps(g)
	if len(overlaps) > 0 {
		b.WriteString("Domain overlaps: ")
		var parts []string
		limit := 5
		if len(overlaps) < limit {
			limit = len(overlaps)
		}
		for _, o := range overlaps[:limit] {
			parts = append(parts, o.ModuleA+" ↔ "+o.ModuleB+" ["+strings.Join(o.SharedKW, ",")+"]")
		}
		b.WriteString(strings.Join(parts, "; ") + "\n")
	}

	if len(roles) > 0 {
		b.WriteString("Key modules: ")
		limit := 8
		if len(roles) < limit {
			limit = len(roles)
		}
		b.WriteString(strings.Join(roles[:limit], "; "))
		b.WriteString("\n")
	}

	return b.String()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func FindRelevantModules(g models.ModuleGraph, keywords []string, maxResults int) []models.ModuleNode {
	type scored struct {
		module models.ModuleNode
		score  int
	}

	var scored_modules []scored
	for _, m := range g.Modules {
		s := ScoreModuleRelevance(m, keywords)
		if s > 0 {
			scored_modules = append(scored_modules, scored{module: m, score: s})
		}
	}

	for i := 0; i < len(scored_modules); i++ {
		for j := i + 1; j < len(scored_modules); j++ {
			if scored_modules[j].score > scored_modules[i].score {
				scored_modules[i], scored_modules[j] = scored_modules[j], scored_modules[i]
			}
		}
	}

	var result []models.ModuleNode
	for i, sm := range scored_modules {
		if i >= maxResults {
			break
		}
		result = append(result, sm.module)
	}
	return result
}

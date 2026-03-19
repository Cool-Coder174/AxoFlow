package commands

import (
	"fmt"
	"strings"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/domains"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/repo/introspect"
	"github.com/axoflow/axoflow/internal/repo/synthesis"
	"github.com/spf13/cobra"
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Scan the current repository and build module graph",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		fmt.Println()
		fmt.Println("  Scanning workspace…")
		fmt.Println()

		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		fmt.Println(repo.FormatProfile(profile))

		fmt.Println("  Building module graph…")
		builder := graph.NewBuilder(a.RepoRoot)
		moduleGraph := builder.Build()

		enricher := introspect.NewManifestEnricher()
		for i := range moduleGraph.Modules {
			enricher.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		structScanner := introspect.NewStructureScanner()
		for i := range moduleGraph.Modules {
			structScanner.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		profile.ModuleCount = len(moduleGraph.Modules)
		profile.Ecosystems = moduleGraph.Ecosystems()
		fmt.Printf("  ✓ Found %d modules\n\n", len(moduleGraph.Modules))

		// AST-backed introspection
		fmt.Println("  Running code introspection…")
		astIntrospector := introspect.NewASTIntrospector()
		introspections := make(map[string]*introspect.ModuleIntrospection)
		for i := range moduleGraph.Modules {
			m := &moduleGraph.Modules[i]
			intro, _ := astIntrospector.IntrospectModule(a.RepoRoot, m)
			if intro != nil && intro.FilesAnalyzed > 0 {
				introspections[m.Path] = intro
				astIntrospector.EnrichModuleFromResult(m, intro)
			}
		}
		fmt.Printf("  ✓ Introspected %d modules\n\n", len(introspections))

		// Build symbol/import maps for domain extraction
		moduleSymbols := make(map[string][]string)
		moduleImports := make(map[string][]string)
		for path, intro := range introspections {
			for _, sym := range intro.ExportedSymbols {
				moduleSymbols[path] = append(moduleSymbols[path], sym.Name)
			}
			moduleImports[path] = intro.AllImports
		}

		// Domain extraction
		fmt.Println("  Extracting domain concepts…")
		domainExtractor := domains.NewExtractor()
		scoredDomains := domainExtractor.Extract(moduleGraph, moduleSymbols, moduleImports)
		for i := range moduleGraph.Modules {
			m := &moduleGraph.Modules[i]
			if kws, ok := scoredDomains[m.Path]; ok {
				m.DomainKeywords = nil
				for _, kw := range kws {
					if len(m.DomainKeywords) >= 15 {
						break
					}
					m.DomainKeywords = append(m.DomainKeywords, kw.Normalized)
				}
			}
		}
		fmt.Printf("  ✓ Domain keywords extracted for %d modules\n\n", len(scoredDomains))

		// Architecture synthesis
		fmt.Println("  Synthesizing architecture…")
		synth := synthesis.New()
		archSummary := synth.Synthesize(moduleGraph, profile, scoredDomains)
		fmt.Println("  ✓ Architecture summary generated")
		fmt.Println()

		if len(moduleGraph.Modules) > 0 {
			fmt.Println(graph.FormatGraph(moduleGraph))
		}

		overlaps := graph.DetectDomainOverlaps(moduleGraph)
		if len(overlaps) > 0 {
			fmt.Println("  Domain Overlaps")
			fmt.Println("  ───────────────")
			for _, o := range overlaps {
				fmt.Printf("    %s ↔ %s  [%s]\n", o.ModuleA, o.ModuleB, joinStr(o.SharedKW, ", "))
			}
			fmt.Println()
		}

		fmt.Println("  Architecture Summary")
		fmt.Println("  ────────────────────")
		for _, line := range strings.Split(archSummary.Format(), "\n") {
			if line != "" {
				fmt.Println("    " + line)
			}
		}
		fmt.Println()

		if a.Store != nil {
			if err := a.Store.SaveRepoProfile(profile); err != nil {
				fmt.Printf("  ⚠ Could not cache scan: %v\n", err)
			} else {
				fmt.Println("  ✓ Profile cached to local database")
			}

			if err := a.Store.SaveModuleGraph(moduleGraph); err != nil {
				fmt.Printf("  ⚠ Could not save module graph: %v\n", err)
			} else {
				fmt.Println("  ✓ Module graph saved")
			}

			memStore := memory.New(a.Store, a.RepoRoot)
			memStore.Refresh(moduleGraph, profile, archSummary.Format())
			fmt.Println("  ✓ Memory refreshed with scan results")
		}

		return nil
	},
}

func joinStr(s []string, sep string) string {
	result := ""
	for i, v := range s {
		if i > 0 {
			result += sep
		}
		result += v
	}
	return result
}

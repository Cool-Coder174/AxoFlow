package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/repo/introspect"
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
			_ = enricher.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		structScanner := introspect.NewStructureScanner()
		for i := range moduleGraph.Modules {
			_ = structScanner.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		profile.ModuleCount = len(moduleGraph.Modules)
		profile.Ecosystems = moduleGraph.Ecosystems()
		fmt.Printf("  ✓ Found %d modules\n\n", len(moduleGraph.Modules))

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
			_ = memStore.Refresh(moduleGraph, profile)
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

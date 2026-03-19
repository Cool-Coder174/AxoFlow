package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/repo/introspect"
	"github.com/spf13/cobra"
)

var modulesCmd = &cobra.Command{
	Use:   "modules",
	Short: "Manage detected modules and packages",
}

var modulesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List detected modules and packages",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		builder := graph.NewBuilder(a.RepoRoot)
		g := builder.Build()

		enricher := introspect.NewManifestEnricher()
		for i := range g.Modules {
			_ = enricher.EnrichModule(a.RepoRoot, &g.Modules[i])
		}

		fmt.Println()
		fmt.Println("  Module Reef")
		fmt.Println("  ───────────")
		if len(g.Modules) == 0 {
			fmt.Println("  No modules detected")
			return nil
		}

		for _, m := range g.Modules {
			icon := "◆"
			if m.IsWorkspace {
				icon = "◈"
			}
			fmt.Printf("  %s %-30s  [%s]  %s\n", icon, m.Name, m.Ecosystem, m.Path)
			if m.Role != "" {
				fmt.Printf("    role: %s\n", m.Role)
			}
		}
		fmt.Printf("\n  Total: %d modules\n\n", len(g.Modules))

		return nil
	},
}

var modulesGraphCmd = &cobra.Command{
	Use:   "graph",
	Short: "Show the full module dependency graph",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		builder := graph.NewBuilder(a.RepoRoot)
		g := builder.Build()

		enricher := introspect.NewManifestEnricher()
		for i := range g.Modules {
			_ = enricher.EnrichModule(a.RepoRoot, &g.Modules[i])
		}

		structScanner := introspect.NewStructureScanner()
		for i := range g.Modules {
			_ = structScanner.EnrichModule(a.RepoRoot, &g.Modules[i])
		}

		fmt.Println()
		fmt.Println(graph.FormatGraph(g))
		return nil
	},
}

func init() {
	modulesCmd.AddCommand(modulesListCmd)
	modulesCmd.AddCommand(modulesGraphCmd)
}

package commands

import (
	"context"
	"fmt"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/config"
	"github.com/spf13/cobra"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Check environment and adapter health",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println()
		fmt.Println("  AxoFlow Doctor")
		fmt.Println("  ──────────────")
		fmt.Println()

		repoRoot, err := config.FindRepoRoot()
		if err != nil {
			fmt.Println("  ✕ Could not locate workspace root")
		} else {
			fmt.Printf("  ✓ Workspace: %s\n", repoRoot)
		}

		if config.Exists(repoRoot) {
			fmt.Println("  ✓ AxoFlow initialized")
		} else {
			fmt.Println("  ○ AxoFlow not initialized (run 'axoflow init')")
		}

		cfg, err := config.Load(repoRoot)
		if err != nil {
			fmt.Printf("  ⚠ Config: %v\n", err)
		} else {
			fmt.Printf("  ✓ Config v%s loaded\n", cfg.Version)
		}

		fmt.Println()
		fmt.Println("  Adapters")
		fmt.Println("  ────────")
		registry := adapters.DefaultRegistry()
		ctx := context.Background()
		for _, a := range registry.All() {
			health := a.Healthcheck(ctx)
			switch health.Status {
			case adapters.HealthOK:
				fmt.Printf("  ✓ %-16s %s\n", a.DisplayName(), health.Detail)
			case adapters.HealthMissing:
				fmt.Printf("  ○ %-16s %s\n", a.DisplayName(), health.Detail)
			case adapters.HealthError:
				fmt.Printf("  ✕ %-16s %s\n", a.DisplayName(), health.Detail)
			}
		}

		fmt.Println()
		return nil
	},
}

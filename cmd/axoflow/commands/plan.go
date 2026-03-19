package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/spf13/cobra"
)

var planCmd = &cobra.Command{
	Use:   "plan [goal]",
	Short: "Create an execution plan for a goal",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		goal := args[0]
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		builder := graph.NewBuilder(a.RepoRoot)
		moduleGraph := builder.Build()
		profile.ModuleCount = len(moduleGraph.Modules)

		input := planner.PlanInput{
			Goal:          goal,
			Profile:       profile,
			Graph:         &moduleGraph,
			PolicyRequire: a.Config.Policy.RequireApproval,
		}

		if a.Store != nil {
			memStore := memory.New(a.Store, a.RepoRoot)
			mem, err := memStore.GetSnapshot()
			if err == nil {
				input.Memory = &mem
			}
		}

		p := planner.New(a.Registry)
		plan := p.CreatePlanWithContext(input)

		fmt.Println()
		fmt.Println("  Plan Hatchery")
		fmt.Println("  ─────────────")
		fmt.Println(planner.FormatPlan(plan))

		if a.Store != nil {
			if err := a.Store.SavePlan(plan); err != nil {
				fmt.Printf("  ⚠ Could not save plan: %v\n", err)
			} else {
				fmt.Println("  ✓ Plan saved to local database")
			}
		}

		return nil
	},
}

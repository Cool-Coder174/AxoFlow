package commands

import (
	"context"
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/runs"
	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run [goal]",
	Short: "Plan and execute a goal through an adapter",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		goal := args[0]
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if err := a.EnsureStore(); err != nil {
			return fmt.Errorf("database: %w", err)
		}

		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		p := planner.New(a.Registry)
		plan := p.CreatePlan(goal, profile, a.Config.Policy.RequireApproval)

		fmt.Println()
		fmt.Println("  Run Stream")
		fmt.Println("  ──────────")
		fmt.Println(planner.FormatPlan(plan))

		if err := a.Store.SavePlan(plan); err != nil {
			return fmt.Errorf("save plan: %w", err)
		}

		runner := runs.New(a.Store, a.Registry)
		run, err := runner.Execute(context.Background(), &plan)
		if err != nil {
			fmt.Printf("\n  ✕ Run failed: %v\n", err)
			return nil
		}

		fmt.Println()
		fmt.Printf("  ✓ Run complete: %s\n", run.ID[:8])
		fmt.Printf("  Status: %s\n", run.Status)
		if !run.EndedAt.IsZero() {
			fmt.Printf("  Duration: %s\n", run.EndedAt.Sub(run.StartedAt).Round(1e6))
		}
		fmt.Println()

		return nil
	},
}

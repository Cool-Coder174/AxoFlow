package commands

import (
	"context"
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/workflow"
	"github.com/spf13/cobra"
)

var planCmd = &cobra.Command{
	Use:   "plan [goal]",
	Short: "Create an execution plan for a goal (requires approval before running)",
	Long: `plan performs a deterministic scan and produces a draft plan for the given goal.

The plan is saved to the local database in status "ready" and must be approved
with 'axoflow approve <plan-id>' before it can be executed with 'axoflow run'.`,
	Args: cobra.ExactArgs(1),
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

		svc, err := workflow.New(a.Store, a.Registry, a.RepoRoot, a.Config.Policy.RequireApproval)
		if err != nil {
			return err
		}

		ctx := context.Background()
		scan, err := svc.Scan(ctx)
		if err != nil {
			return err
		}
		plan, err := svc.CreatePlan(ctx, goal, scan)
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Println("  Plan Hatchery")
		fmt.Println("  ─────────────")
		fmt.Println(planner.FormatPlan(plan))
		fmt.Printf("  Digest:   %s\n", plan.Digest)
		fmt.Println()
		fmt.Printf("  Next: axoflow approve %s\n", plan.ID[:8])
		fmt.Println()
		return nil
	},
}

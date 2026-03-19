package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/spf13/cobra"
)

var plansCmd = &cobra.Command{
	Use:   "plans",
	Short: "Manage stored plans",
}

var plansListCmd = &cobra.Command{
	Use:   "list",
	Short: "List stored plans",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database — run 'axoflow init' first")
		}

		plans, err := a.Store.ListPlans(25)
		if err != nil {
			return fmt.Errorf("list plans: %w", err)
		}

		fmt.Println()
		fmt.Println("  Plan Hatchery — History")
		fmt.Println("  ───────────────────────")

		if len(plans) == 0 {
			fmt.Println("  No plans stored yet")
			return nil
		}

		for _, p := range plans {
			goalTrunc := p.Goal
			if len(goalTrunc) > 60 {
				goalTrunc = goalTrunc[:57] + "…"
			}
			fmt.Printf("  %s  %-8s  %-12s  %s\n",
				p.ID[:8], p.Status, p.Adapter, goalTrunc)
		}
		fmt.Printf("\n  Total: %d plans\n\n", len(plans))

		return nil
	},
}

var planShowCmd = &cobra.Command{
	Use:   "show [plan-id]",
	Short: "Show plan details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database — run 'axoflow init' first")
		}

		plan, err := a.Store.GetPlan(args[0])
		if err != nil {
			return fmt.Errorf("plan not found: %w", err)
		}

		fmt.Println()
		fmt.Println(planner.FormatPlan(plan))
		return nil
	},
}

func init() {
	plansCmd.AddCommand(plansListCmd)
	plansCmd.AddCommand(planShowCmd)
}

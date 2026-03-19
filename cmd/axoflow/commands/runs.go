package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/logs"
	"github.com/spf13/cobra"
)

var runsCmd = &cobra.Command{
	Use:   "runs",
	Short: "Manage run history",
}

var runsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List past runs",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database — run 'axoflow init' first")
		}

		runsList, err := a.Store.ListRuns(25)
		if err != nil {
			return fmt.Errorf("list runs: %w", err)
		}

		fmt.Println()
		fmt.Println("  Run Stream — History")
		fmt.Println("  ────────────────────")

		if len(runsList) == 0 {
			fmt.Println("  No runs recorded yet")
			return nil
		}

		for _, r := range runsList {
			duration := ""
			if !r.EndedAt.IsZero() {
				duration = r.EndedAt.Sub(r.StartedAt).Round(1e6).String()
			}
			dryTag := ""
			if r.DryRun {
				dryTag = " [dry]"
			}
			fmt.Printf("  %s  %-8s  %-12s  %s%s\n",
				r.ID[:8], r.Status, r.Adapter, duration, dryTag)
		}
		fmt.Printf("\n  Total: %d runs\n\n", len(runsList))

		return nil
	},
}

var runsShowCmd = &cobra.Command{
	Use:   "show [run-id]",
	Short: "Show run details with event stream",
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

		logger := logs.New(a.Store)
		output, err := logger.ReplayRun(args[0])
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Println(output)
		return nil
	},
}

func init() {
	runsCmd.AddCommand(runsListCmd)
	runsCmd.AddCommand(runsShowCmd)
}

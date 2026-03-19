package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/logs"
	"github.com/spf13/cobra"
)

var replayCmd = &cobra.Command{
	Use:   "replay [run-id]",
	Short: "Replay events from a previous run",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		runID := args[0]
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database found — run 'axoflow init' first")
		}

		logger := logs.New(a.Store)
		output, err := logger.ReplayRun(runID)
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Println("  Run Replay")
		fmt.Println("  ──────────")
		fmt.Println(output)

		return nil
	},
}

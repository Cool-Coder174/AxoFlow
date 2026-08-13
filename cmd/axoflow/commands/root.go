package commands

import (
	"github.com/spf13/cobra"
)

const asciiLogo = `
    ┌─────────────────────────────────┐
    │      ~~~  AxoFlow  ~~~          │
    │   ><(((º>  coding agent         │
    │            orchestration        │
    └─────────────────────────────────┘`

var rootCmd = &cobra.Command{
	Use:   "axoflow",
	Short: "AxoFlow — TUI-first coding agent orchestration",
	Long: asciiLogo + `

  AxoFlow is a terminal-native control plane for the Cursor Agent CLI.
  Scan a repo, build a deterministic plan, approve it, then delegate
  execution to the Cursor Agent — all from a polished TUI.

  MVP journey:
    axoflow scan
    axoflow plan "<goal>"
    axoflow approve <plan-id>
    axoflow run <plan-id> [--dry-run]

  Run without arguments to launch the interactive TUI.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runTUI()
	},
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(tuiCmd)
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(doctorCmd)
	rootCmd.AddCommand(scanCmd)
	rootCmd.AddCommand(planCmd)
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(adaptersCmd)
	rootCmd.AddCommand(replayCmd)
	rootCmd.AddCommand(skillsCmd)
	rootCmd.AddCommand(policyCmd)
	rootCmd.AddCommand(memoryCmd)
	rootCmd.AddCommand(modulesCmd)
	rootCmd.AddCommand(plansCmd)
	rootCmd.AddCommand(runsCmd)
}

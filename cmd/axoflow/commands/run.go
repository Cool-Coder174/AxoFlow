package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/cursoragent"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/workflow"
	"github.com/spf13/cobra"
)

var (
	dryRunFlag  bool
	runTimeout  time.Duration
	runLive     bool
)

var runCmd = &cobra.Command{
	Use:   "run [plan-id]",
	Short: "Execute an approved plan through its adapter",
	Long: `run executes a plan that has been previously approved with
'axoflow approve <plan-id>'. The plan's canonical digest and repository
snapshot are re-verified at the moment of execution; a mismatch causes
the run to be refused before any child agent is spawned.

Use --dry-run to preview the invocations without spawning the agent.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		planID := args[0]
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

		// The MVP path uses one Cursor Agent process per approved plan.
		// Any other adapter routes through the generic per-step runner,
		// which remains available for future adapter expansion.
		var runner workflow.Runner
		plan, err := a.Store.GetPlan(planID)
		if err == nil && plan.Adapter == cursoragent.AdapterName {
			runner = cursoragent.NewRunner(a.Store)
		} else {
			runner = workflow.NewAdapterRunner(a.Store, a.Registry)
		}

		opts := workflow.ExecuteOptions{
			DryRun:  dryRunFlag && !runLive,
			Timeout: runTimeout,
		}

		fmt.Println()
		if opts.DryRun {
			fmt.Println("  Mode: dry-run (no filesystem changes)")
		} else {
			fmt.Println("  Mode: live execution")
		}
		fmt.Println()

		run, err := svc.Execute(context.Background(), planID, runner, opts)
		if err != nil {
			if isRefusalError(err) {
				fmt.Printf("  ✕ Refused: %v\n", err)
				return err
			}
			fmt.Printf("  ✕ Run failed: %v\n", err)
			return err
		}

		fmt.Printf("  Run:      %s\n", run.ID[:8])
		fmt.Printf("  Status:   %s\n", run.Status)
		if run.Reason != "" {
			fmt.Printf("  Reason:   %s\n", run.Reason)
		}
		if run.ChangesMayExist {
			fmt.Println("  Warning:  changes_may_exist — inspect the working tree before rerunning.")
		}
		if !run.EndedAt.IsZero() {
			fmt.Printf("  Duration: %s\n", run.EndedAt.Sub(run.StartedAt).Round(time.Millisecond))
		}
		fmt.Println()

		if run.Status != models.RunStatusDone {
			return fmt.Errorf("run ended with status %s", run.Status)
		}
		return nil
	},
}

func isRefusalError(err error) bool {
	return errors.Is(err, workflow.ErrNotApproved) ||
		errors.Is(err, workflow.ErrDigestMismatch) ||
		errors.Is(err, workflow.ErrStaleSnapshot) ||
		errors.Is(err, workflow.ErrTerminalPlan) ||
		errors.Is(err, workflow.ErrInvalidTransition) ||
		errors.Is(err, workflow.ErrActiveRun) ||
		errors.Is(err, workflow.ErrPathEscape) ||
		errors.Is(err, workflow.ErrAdapterMissing) ||
		errors.Is(err, workflow.ErrPlanNotFound)
}

func init() {
	runCmd.Flags().BoolVar(&dryRunFlag, "dry-run", false, "Preview the run without spawning the agent")
	runCmd.Flags().BoolVar(&runLive, "live", false, "Force live execution even if --dry-run is set (kept for scripts)")
	runCmd.Flags().DurationVar(&runTimeout, "timeout", 30*time.Minute, "Maximum wall-clock duration for the run")
}

package commands

import (
	"context"
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/planner"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/runs"
	"github.com/spf13/cobra"
)

var dryRunFlag bool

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

		builder := graph.NewBuilder(a.RepoRoot)
		moduleGraph := builder.Build()
		profile.ModuleCount = len(moduleGraph.Modules)

		input := planner.PlanInput{
			Goal:          goal,
			Profile:       profile,
			Graph:         &moduleGraph,
			PolicyRequire: a.Config.Policy.RequireApproval,
		}

		memStore := memory.New(a.Store, a.RepoRoot)
		mem, err := memStore.GetSnapshot()
		if err == nil {
			input.Memory = &mem
		}

		p := planner.New(a.Registry)
		plan := p.CreatePlanWithContext(input)

		fmt.Println()
		fmt.Println("  Run Stream")
		fmt.Println("  ──────────")
		fmt.Println(planner.FormatPlan(plan))

		if err := a.Store.SavePlan(plan); err != nil {
			return fmt.Errorf("save plan: %w", err)
		}

		runner := runs.New(a.Store, a.Registry)
		runner.DryRun = dryRunFlag

		run, err := runner.Execute(context.Background(), &plan)
		if err != nil {
			fmt.Printf("\n  ✕ Run failed: %v\n", err)
			return nil
		}

		_ = memStore.RecordRunResult(plan.Goal, plan.Adapter, run.Status == "done")

		fmt.Println()
		fmt.Printf("  ✓ Run complete: %s\n", run.ID[:8])
		fmt.Printf("  Status: %s\n", run.Status)
		if run.DryRun {
			fmt.Println("  Mode: dry-run")
		}
		if !run.EndedAt.IsZero() {
			fmt.Printf("  Duration: %s\n", run.EndedAt.Sub(run.StartedAt).Round(1e6))
		}
		fmt.Println()

		return nil
	},
}

func init() {
	runCmd.Flags().BoolVar(&dryRunFlag, "dry-run", false, "Execute in dry-run mode (no writes)")
}

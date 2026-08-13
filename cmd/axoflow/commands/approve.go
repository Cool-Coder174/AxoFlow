package commands

import (
	"context"
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/workflow"
	"github.com/spf13/cobra"
)

var approveCmd = &cobra.Command{
	Use:   "approve [plan-id]",
	Short: "Approve a plan for execution",
	Long: `approve locks the plan's canonical digest and captures the current
repository snapshot (git HEAD, dirty state). The runner refuses to execute
any plan whose digest or snapshot no longer matches, so approval is durable
and tamper-evident.`,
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

		plan, err := svc.ApprovePlan(context.Background(), planID)
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Printf("  ✓ Approved %s\n", plan.ID[:8])
		fmt.Printf("  Digest:   %s\n", plan.ApprovedDigest)
		if plan.RepoHead != "" {
			dirty := ""
			if plan.RepoDirty {
				dirty = " (dirty)"
			}
			fmt.Printf("  HEAD:     %s%s\n", plan.RepoHead, dirty)
		}
		fmt.Printf("  Adapter:  %s\n", plan.Adapter)
		fmt.Println()
		fmt.Printf("  Next: axoflow run %s [--dry-run]\n", plan.ID[:8])
		fmt.Println()
		return nil
	},
}

var rejectReason string

var rejectCmd = &cobra.Command{
	Use:   "reject [plan-id]",
	Short: "Reject a plan so it cannot be executed",
	Args:  cobra.ExactArgs(1),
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
		plan, err := svc.RejectPlan(context.Background(), planID, rejectReason)
		if err != nil {
			return err
		}
		fmt.Printf("  ✕ Rejected %s (%s)\n", plan.ID[:8], plan.Status)
		return nil
	},
}

func init() {
	rejectCmd.Flags().StringVarP(&rejectReason, "reason", "r", "", "Reason for rejection")
	rootCmd.AddCommand(approveCmd)
	rootCmd.AddCommand(rejectCmd)
}

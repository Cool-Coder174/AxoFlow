package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/policy"
	"github.com/spf13/cobra"
)

var policyCmd = &cobra.Command{
	Use:   "policy",
	Short: "View and manage execution policy",
}

var policyShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current policy configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		pol := a.Config.Policy
		if len(pol.Rules) == 0 {
			pol = policy.DefaultPolicy()
		}

		fmt.Println()
		fmt.Println(policy.FormatPolicy(pol))
		return nil
	},
}

func init() {
	policyCmd.AddCommand(policyShowCmd)
}

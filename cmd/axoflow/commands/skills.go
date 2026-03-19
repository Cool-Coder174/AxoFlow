package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/skills"
	"github.com/spf13/cobra"
)

var skillsCmd = &cobra.Command{
	Use:   "skills",
	Short: "Manage AxoFlow skills",
}

var skillsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List stored skills",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			fmt.Println("  No database found. Run 'axoflow init' first.")
			return nil
		}

		mgr := skills.New(a.Store)
		list, err := mgr.List()
		if err != nil {
			return err
		}

		fmt.Println()
		fmt.Println("  Skills")
		fmt.Println("  ──────")
		fmt.Println(skills.FormatSkills(list))

		return nil
	},
}

func init() {
	skillsCmd.AddCommand(skillsListCmd)
}

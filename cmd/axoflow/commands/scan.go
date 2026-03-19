package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/spf13/cobra"
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Scan the current repository",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		fmt.Println()
		fmt.Println("  Scanning workspace…")
		fmt.Println()

		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		fmt.Println(repo.FormatProfile(profile))

		if a.Store != nil {
			if err := a.Store.SaveRepoProfile(profile); err != nil {
				fmt.Printf("  ⚠ Could not cache scan: %v\n", err)
			} else {
				fmt.Println("  ✓ Scan cached to local database")
			}
		}

		return nil
	},
}

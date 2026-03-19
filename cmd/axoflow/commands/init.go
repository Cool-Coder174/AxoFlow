package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/config"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/skills"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize AxoFlow in the current repository",
	RunE: func(cmd *cobra.Command, args []string) error {
		repoRoot, err := config.FindRepoRoot()
		if err != nil {
			return err
		}

		if config.Exists(repoRoot) {
			fmt.Println("  AxoFlow is already initialized in this repository.")
			return nil
		}

		cfg := config.DefaultConfig()
		if err := config.Save(repoRoot, cfg); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
		fmt.Println("  ✓ Config created at", config.ConfigFilePath(repoRoot))

		store, err := db.Open(config.DBPath(repoRoot))
		if err != nil {
			return fmt.Errorf("init db: %w", err)
		}
		defer store.Close()
		fmt.Println("  ✓ Database initialized")

		mgr := skills.New(store)
		if err := mgr.SeedDefaults(); err != nil {
			fmt.Printf("  ⚠ Could not seed default skills: %v\n", err)
		} else {
			fmt.Println("  ✓ Default skills seeded")
		}

		fmt.Println()
		fmt.Println("  AxoFlow initialized. You're in the current now.")
		fmt.Println("  Run 'axoflow scan' to analyze this repository.")
		return nil
	},
}

package commands

import (
	"fmt"

	"github.com/axoflow/axoflow/internal/app"
	"github.com/axoflow/axoflow/internal/config"
	"github.com/axoflow/axoflow/internal/memory"
	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo"
	"github.com/axoflow/axoflow/internal/repo/graph"
	"github.com/axoflow/axoflow/internal/repo/introspect"
	"github.com/spf13/cobra"
)

var memoryCmd = &cobra.Command{
	Use:   "memory",
	Short: "Manage repo memory",
}

var memoryShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show current repo memory snapshot",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database — run 'axoflow init' first")
		}

		memStore := memory.New(a.Store, a.RepoRoot)
		mem, err := memStore.GetSnapshot()
		if err != nil {
			return fmt.Errorf("memory: %w", err)
		}

		fmt.Println()
		fmt.Println(memory.FormatMemory(mem))

		snapshotPath, err := memStore.ExportSnapshot(config.ConfigDirPath(a.RepoRoot))
		if err == nil {
			fmt.Printf("  ✓ JSON snapshot exported: %s\n\n", snapshotPath)
		}

		return nil
	},
}

var memoryNotesCmd = &cobra.Command{
	Use:   "notes",
	Short: "List all stored memory notes",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if a.Store == nil {
			return fmt.Errorf("no database — run 'axoflow init' first")
		}

		memStore := memory.New(a.Store, a.RepoRoot)
		kind, _ := cmd.Flags().GetString("kind")

		var notes []models.MemoryNote
		if kind != "" {
			notes, err = memStore.NotesForKind(models.NoteKind(kind))
		} else {
			mem, e := memStore.GetSnapshot()
			err = e
			notes = mem.Notes
		}
		if err != nil {
			return fmt.Errorf("notes: %w", err)
		}

		fmt.Println()
		fmt.Println("  Memory Notes")
		fmt.Println("  ────────────")
		if kind != "" {
			fmt.Printf("  filter: %s\n\n", kind)
		}
		fmt.Println(memory.FormatNotes(notes))
		fmt.Printf("  Total: %d notes\n\n", len(notes))

		return nil
	},
}

var memoryRefreshCmd = &cobra.Command{
	Use:   "refresh",
	Short: "Rescan the repo and merge findings into memory",
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := app.Initialize()
		if err != nil {
			return err
		}
		defer a.Close()

		if err := a.EnsureStore(); err != nil {
			return fmt.Errorf("database: %w", err)
		}

		fmt.Println()
		fmt.Println("  Refreshing memory…")

		profile, err := repo.Scan(a.RepoRoot)
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		builder := graph.NewBuilder(a.RepoRoot)
		moduleGraph := builder.Build()

		enricher := introspect.NewManifestEnricher()
		for i := range moduleGraph.Modules {
			_ = enricher.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}
		structScanner := introspect.NewStructureScanner()
		for i := range moduleGraph.Modules {
			_ = structScanner.EnrichModule(a.RepoRoot, &moduleGraph.Modules[i])
		}

		profile.ModuleCount = len(moduleGraph.Modules)
		profile.Ecosystems = moduleGraph.Ecosystems()

		_ = a.Store.SaveRepoProfile(profile)
		_ = a.Store.SaveModuleGraph(moduleGraph)

		memStore := memory.New(a.Store, a.RepoRoot)
		_ = memStore.Refresh(moduleGraph, profile)

		mem, _ := memStore.GetSnapshot()

		fmt.Printf("  ✓ Scanned %d modules\n", len(moduleGraph.Modules))
		fmt.Printf("  ✓ Memory refreshed: %d notes\n", len(mem.Notes))

		snapshotPath, err := memStore.ExportSnapshot(config.ConfigDirPath(a.RepoRoot))
		if err == nil {
			fmt.Printf("  ✓ Snapshot: %s\n", snapshotPath)
		}

		fmt.Println()
		return nil
	},
}

func init() {
	memoryNotesCmd.Flags().String("kind", "", "Filter by note kind (module, relationship, domain, architecture, run_result, command)")
	memoryCmd.AddCommand(memoryShowCmd)
	memoryCmd.AddCommand(memoryNotesCmd)
	memoryCmd.AddCommand(memoryRefreshCmd)
}

package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/spf13/cobra"
)

var adaptersCmd = &cobra.Command{
	Use:   "adapters",
	Short: "Manage coding agent adapters",
}

var adaptersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all registered adapters",
	RunE: func(cmd *cobra.Command, args []string) error {
		registry := adapters.DefaultRegistry()

		fmt.Println()
		fmt.Println("  Adapter Pond")
		fmt.Println("  ────────────")
		for _, a := range registry.All() {
			detected := "○ not found"
			if a.Detect() {
				detected = "✓ available"
			}
			caps := capNames(a.Capabilities())
			fmt.Printf("  %-16s [%s]  caps: %s\n", a.DisplayName(), detected, caps)
		}
		fmt.Println()
		return nil
	},
}

var adaptersTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Test adapter detection and health",
	RunE: func(cmd *cobra.Command, args []string) error {
		registry := adapters.DefaultRegistry()
		ctx := context.Background()

		fmt.Println()
		fmt.Println("  Adapter Health Check")
		fmt.Println("  ────────────────────")
		for _, a := range registry.All() {
			h := a.Healthcheck(ctx)
			icon := "✕"
			if h.Status == adapters.HealthOK {
				icon = "✓"
			} else if h.Status == adapters.HealthMissing {
				icon = "○"
			}
			fmt.Printf("  %s %-16s %s", icon, a.DisplayName(), h.Detail)
			if h.Version != "" {
				fmt.Printf("  (v%s)", h.Version)
			}
			fmt.Println()
		}
		fmt.Println()
		return nil
	},
}

func init() {
	adaptersCmd.AddCommand(adaptersListCmd)
	adaptersCmd.AddCommand(adaptersTestCmd)
}

func capNames(caps []adapters.Capability) string {
	names := make([]string, len(caps))
	for i, c := range caps {
		names[i] = string(c)
	}
	return strings.Join(names, ", ")
}

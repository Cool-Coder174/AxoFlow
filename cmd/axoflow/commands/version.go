package commands

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

// Build metadata. Populated at link time via -ldflags:
//
//	-X github.com/axoflow/axoflow/cmd/axoflow/commands.Version=<v>
//	-X github.com/axoflow/axoflow/cmd/axoflow/commands.Commit=<sha>
//	-X github.com/axoflow/axoflow/cmd/axoflow/commands.BuildDate=<iso8601>
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print AxoFlow version and build metadata",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Printf("axoflow %s\n", Version)
		fmt.Printf("  commit:    %s\n", Commit)
		fmt.Printf("  built:     %s\n", BuildDate)
		fmt.Printf("  go:        %s\n", runtime.Version())
		fmt.Printf("  platform:  %s/%s\n", runtime.GOOS, runtime.GOARCH)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}

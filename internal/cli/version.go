package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// version is set at build time with -ldflags "-X ...cli.version=1.2.3".
var version = "dev"

// versionReport is the JSON form of the version command's output.
type versionReport struct {
	Version string `json:"version"`
}

func newVersionCommand(shared *options) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the Mutascope version",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report := versionReport{Version: version}
			if shared.json {
				return writeJSON(command.OutOrStdout(), report)
			}
			_, err := fmt.Fprintf(command.OutOrStdout(), "mutascope %s\n", report.Version)
			return err
		},
	}
}

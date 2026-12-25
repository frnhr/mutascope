package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/frnhr/mutascope/internal/daemon"
)

// version is set at build time with -ldflags "-X ...cli.version=1.2.3".
var version = "dev"

// versionReport is the JSON form of the version command's output.
type versionReport struct {
	Version string `json:"version"`
	// Mutagen is the only Mutagen version this build works with.
	Mutagen string `json:"mutagen"`
}

func newVersionCommand(shared *options) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the Mutascope version",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			report := versionReport{Version: version, Mutagen: daemon.MutagenVersion}
			if shared.json {
				return writeJSON(command.OutOrStdout(), report)
			}
			_, err := fmt.Fprintf(command.OutOrStdout(), "mutascope %s (for Mutagen %s)\n", report.Version, report.Mutagen)
			return err
		},
	}
}

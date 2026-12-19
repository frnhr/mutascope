// Package cli implements the mutascope command line. It formats results from
// the core and passes commands on; it holds no behavior of its own.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Exit codes, as defined in spec/04-cli.md.
const (
	ExitOK       = 0
	ExitFindings = 1
	ExitFailure  = 2
)

// errFindings is returned by a command that ran correctly and found something
// wrong. The command has already reported the findings.
var errFindings = errors.New("findings exist")

// options holds the flags shared by all commands.
type options struct {
	json bool
}

// Run executes the command line and returns the process exit code.
func Run(arguments []string, stdout, stderr io.Writer) int {
	root := newRootCommand()
	// Cobra reads os.Args when given nil arguments.
	if arguments == nil {
		arguments = []string{}
	}
	root.SetArgs(arguments)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.Execute()
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, errFindings):
		return ExitFindings
	default:
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return ExitFailure
	}
}

func newRootCommand() *cobra.Command {
	shared := &options{}

	root := &cobra.Command{
		Use:           "mutascope",
		Short:         "A companion to Mutagen file synchronization",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		// A root command that can run makes cobra reject unknown commands
		// instead of printing help and exiting with success.
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
	}
	root.PersistentFlags().BoolVar(&shared.json, "json", false, "Print JSON")
	root.CompletionOptions.HiddenDefaultCmd = true

	root.AddCommand(newVersionCommand(shared))

	return root
}

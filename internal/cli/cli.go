// Package cli implements the mutascope command line. It formats results from
// the core and passes commands on; it holds no behavior of its own.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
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

// sessionSource is what commands need from the daemon client.
type sessionSource interface {
	List(ctx context.Context, query daemon.Query, previousIndex uint64) (daemon.Snapshot, error)
	Close() error
}

// connector opens a sessionSource. Tests replace it.
type connector func(ctx context.Context) (sessionSource, error)

// connectToDaemon is the connector used outside tests.
func connectToDaemon(ctx context.Context) (sessionSource, error) {
	endpoint, err := daemon.EndpointPath()
	if err != nil {
		return nil, err
	}
	return daemon.Connect(ctx, endpoint)
}

// Run executes the command line and returns the process exit code. An
// interrupt or a termination signal cancels the running command.
func Run(arguments []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The first signal cancels the command. After it, signals get their
	// default effect back, so a second one ends a command that cannot react,
	// for example because it is blocked on a full output pipe.
	go func() {
		<-ctx.Done()
		stop()
	}()
	return run(ctx, connectToDaemon, arguments, stdout, stderr)
}

func run(ctx context.Context, connect connector, arguments []string, stdout, stderr io.Writer) int {
	root := newRootCommand(connect)
	// Cobra reads os.Args when given nil arguments.
	if arguments == nil {
		arguments = []string{}
	}
	root.SetArgs(arguments)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.ExecuteContext(ctx)
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, errFindings):
		return ExitFindings
	default:
		// The message can quote text from outside, such as a session name.
		fmt.Fprintf(stderr, "Error: %s\n", session.Printable(err.Error()))
		return ExitFailure
	}
}

func newRootCommand(connect connector) *cobra.Command {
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
	root.AddCommand(newStatusCommand(shared, connect))
	root.AddCommand(newWatchCommand(shared, connect))

	return root
}

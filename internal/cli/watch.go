package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

// watchInterval is the shortest time between two updates of the view. Tests
// shorten it.
var watchInterval = 250 * time.Millisecond

func newWatchCommand(shared *options, connect connector) *cobra.Command {
	var labelSelector string

	command := &cobra.Command{
		Use:   "watch [session...]",
		Short: "Show all sessions live, until interrupted",
		RunE: func(command *cobra.Command, arguments []string) error {
			ctx := command.Context()
			output := command.OutOrStdout()

			source, err := connect(ctx)
			if err != nil {
				// An interrupt is how a watch ends, also while it connects.
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			defer source.Close()

			var show func(session.Report) error
			if terminal := terminalOf(output); shared.json {
				show = jsonLinesView(output)
			} else if terminal != nil {
				view := &liveView{writer: output, size: screenSize(terminal)}
				var stop func()
				show, stop = view.startOnFirstShow(ctx)
				defer stop()
			} else {
				show = appendingView(output)
			}

			query := daemon.Query{Specifications: arguments, LabelSelector: labelSelector}
			return daemon.Watch(ctx, source, query, watchInterval, func(snapshot daemon.Snapshot) error {
				return show(session.NewReport(snapshot.Sessions))
			})
		},
	}
	command.Flags().StringVar(&labelSelector, "label-selector", "", "Select sessions by label")

	return command
}

// terminalOf returns writer as a file if the live view can draw on it, and
// nil if not.
func terminalOf(writer io.Writer) *os.File {
	// A Windows console interprets the live view's control sequences only in
	// a mode that Mutascope does not set yet.
	if runtime.GOOS == "windows" {
		return nil
	}
	if file, ok := writer.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		return file
	}
	return nil
}

// screenSize returns the width and height of the terminal that file is, or
// zeros if they cannot be read.
func screenSize(file *os.File) func() (int, int) {
	return func() (int, int) {
		width, height, err := term.GetSize(int(file.Fd()))
		if err != nil {
			return 0, 0
		}
		return width, height
	}
}

// jsonLinesView prints each report as one line of JSON.
func jsonLinesView(writer io.Writer) func(session.Report) error {
	return onChange(renderJSONLine, func(line string) error {
		_, err := io.WriteString(writer, line)
		return err
	})
}

// appendingView prints each report below the previous one, for output that is
// not a terminal.
func appendingView(writer io.Writer) func(session.Report) error {
	first := true
	return onChange(renderTable, func(table string) error {
		if !first {
			table = "\n" + table
		}
		first = false
		_, err := io.WriteString(writer, table)
		return err
	})
}

// onChange renders each report and passes the result to write, unless it is
// identical to the one before. The daemon reports a change when any of its
// sessions changes, including ones that are not selected or not shown.
func onChange(render func(session.Report) (string, error), write func(string) error) func(session.Report) error {
	var previous string
	return func(report session.Report) error {
		rendered, err := render(report)
		if err != nil {
			return err
		}
		if rendered == previous {
			return nil
		}
		previous = rendered
		return write(rendered)
	}
}

func renderTable(report session.Report) (string, error) {
	var buffer bytes.Buffer
	err := writeStatusTable(&buffer, report)
	return buffer.String(), err
}

func renderJSONLine(report session.Report) (string, error) {
	var buffer bytes.Buffer
	err := json.NewEncoder(&buffer).Encode(report)
	return buffer.String(), err
}

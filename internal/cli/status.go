package cli

import (
	"github.com/spf13/cobra"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

// statusReport is what status prints: the sessions, worst first, and their
// summary. It is also the JSON form of the output.
type statusReport struct {
	Summary  session.Summary   `json:"summary"`
	Sessions []session.Session `json:"sessions"`
}

func newStatusReport(sessions []session.Session) statusReport {
	return statusReport{
		Summary:  session.Summarize(sessions),
		Sessions: session.SortByState(sessions),
	}
}

func newStatusCommand(shared *options, connect connector) *cobra.Command {
	var labelSelector string

	command := &cobra.Command{
		Use:   "status [session...]",
		Short: "Show all sessions and one summary state",
		RunE: func(command *cobra.Command, arguments []string) error {
			source, err := connect(command.Context())
			if err != nil {
				return err
			}
			defer source.Close()

			query := daemon.Query{Specifications: arguments, LabelSelector: labelSelector}
			snapshot, err := source.List(command.Context(), query, 0)
			if err != nil {
				return err
			}

			report := newStatusReport(snapshot.Sessions)
			if shared.json {
				err = writeJSON(command.OutOrStdout(), report)
			} else {
				err = writeStatusTable(command.OutOrStdout(), report)
			}
			if err != nil {
				return err
			}
			if report.Summary.State == session.StateProblem {
				return errFindings
			}
			return nil
		},
	}
	command.Flags().StringVar(&labelSelector, "label-selector", "", "Select sessions by label")

	return command
}

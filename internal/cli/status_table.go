package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/frnhr/mutascope/internal/session"
)

// writeStatusTable prints one row per session and a summary line.
//
// Names, URLs and error messages come from outside Mutascope, so every cell
// goes through printable.
func writeStatusTable(writer io.Writer, report session.Report) error {
	if len(report.Sessions) == 0 {
		_, err := fmt.Fprintln(writer, "No sessions")
		return err
	}

	rows := [][]string{{"STATE", "SESSION", "ALPHA", "BETA", "DETAIL"}}
	for _, item := range report.Sessions {
		rows = append(rows, []string{
			string(item.State()),
			session.Printable(item.Label()),
			session.Printable(item.Alpha.URL),
			session.Printable(item.Beta.URL),
			session.Printable(item.Detail()),
		})
	}
	_, err := fmt.Fprintf(writer, "%s\n%s\n", alignColumns(rows), report.Summary)
	return err
}

// alignColumns formats rows as lines with aligned columns. Widths are
// measured in terminal cells, so wide and combining characters keep the
// columns straight.
func alignColumns(rows [][]string) string {
	const gap = 2

	var widths []int
	for _, row := range rows {
		for column, cell := range row {
			if column == len(widths) {
				widths = append(widths, 0)
			}
			widths[column] = max(widths[column], runewidth.StringWidth(cell))
		}
	}

	var table strings.Builder
	for _, row := range rows {
		var line strings.Builder
		for column, cell := range row {
			line.WriteString(cell)
			line.WriteString(strings.Repeat(" ", widths[column]-runewidth.StringWidth(cell)+gap))
		}
		table.WriteString(strings.TrimRight(line.String(), " "))
		table.WriteString("\n")
	}
	return table.String()
}

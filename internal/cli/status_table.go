package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/frnhr/mutascope/internal/session"
)

// writeStatusTable prints one row per session and a summary line.
func writeStatusTable(writer io.Writer, report session.Report) error {
	_, err := io.WriteString(writer, statusTable(report, true))
	return err
}

// statusTable formats the status table. Without endpoints, it leaves out the
// ALPHA and BETA columns.
//
// Names, URLs and error messages come from outside Mutascope, so every cell
// goes through printable.
func statusTable(report session.Report, withEndpoints bool) string {
	if len(report.Sessions) == 0 {
		return "No sessions\n"
	}

	header := []string{"STATE", "SESSION", "ALPHA", "BETA", "DETAIL"}
	if !withEndpoints {
		header = []string{"STATE", "SESSION", "DETAIL"}
	}
	rows := [][]string{header}
	for _, item := range report.Sessions {
		row := []string{string(item.State()), session.Printable(item.Label())}
		if withEndpoints {
			row = append(row, session.Printable(item.Alpha.URL), session.Printable(item.Beta.URL))
		}
		rows = append(rows, append(row, session.Printable(item.Detail())))
	}
	return fmt.Sprintf("%s\n%s\n", alignColumns(rows), report.Summary)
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

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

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
			printable(item.Label()),
			printable(item.Alpha.URL),
			printable(item.Beta.URL),
			printable(item.Detail()),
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

// printable makes text safe to print: characters that are not printable, such
// as newlines, tabs and terminal escape sequences, are replaced by their Go
// escapes. Without it, a file name or an error message from a remote host
// could redraw the terminal or fake a table row.
func printable(text string) string {
	if !strings.ContainsFunc(text, isUnprintable) {
		return text
	}
	var safe strings.Builder
	for _, character := range text {
		if isUnprintable(character) {
			quoted := strconv.QuoteRuneToASCII(character)
			safe.WriteString(quoted[1 : len(quoted)-1])
		} else {
			safe.WriteRune(character)
		}
	}
	return safe.String()
}

func isUnprintable(character rune) bool {
	return !unicode.IsPrint(character)
}

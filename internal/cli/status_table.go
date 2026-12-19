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
			printable(sessionLabel(item)),
			printable(item.Alpha.URL),
			printable(item.Beta.URL),
			printable(sessionDetail(item)),
		})
	}
	_, err := fmt.Fprintf(writer, "%s\n%s\n", alignColumns(rows), summaryLine(report.Summary))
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

// sessionLabel is the session's name, or its identifier if it has no name.
func sessionLabel(item session.Session) string {
	if item.Name != "" {
		return item.Name
	}
	return item.Identifier
}

// sessionDetail says why a session is in its state, in a few words.
func sessionDetail(item session.Session) string {
	switch item.State() {
	case session.StateProblem:
		return problemDetail(item)
	case session.StateConnecting:
		return string(item.Status)
	case session.StateSyncing:
		return syncingDetail(item)
	default:
		return ""
	}
}

func problemDetail(item session.Session) string {
	var parts []string
	if strings.HasPrefix(string(item.Status), "halted-") {
		parts = append(parts, string(item.Status))
	}
	if item.LastError != "" {
		firstLine, _, _ := strings.Cut(item.LastError, "\n")
		parts = append(parts, firstLine)
	}
	if item.Conflicts > 0 {
		parts = append(parts, count(item.Conflicts, "conflict"))
	}
	if problems := item.Problems(); problems > 0 {
		parts = append(parts, count(problems, "problem"))
	}
	return strings.Join(parts, "; ")
}

func syncingDetail(item session.Session) string {
	var staging *session.Staging
	switch item.Status {
	case session.StatusStagingAlpha:
		staging = item.Alpha.Staging
	case session.StatusStagingBeta:
		staging = item.Beta.Staging
	}
	if staging == nil {
		return string(item.Status)
	}
	return fmt.Sprintf("%s %d/%d files", item.Status, staging.ReceivedFiles, staging.ExpectedFiles)
}

// summaryLine reads like "problem: 1 problem, 2 syncing, 8 idle".
func summaryLine(summary session.Summary) string {
	var parts []string
	for _, group := range []struct {
		count int
		state session.State
	}{
		{summary.Problem, session.StateProblem},
		{summary.Connecting, session.StateConnecting},
		{summary.Syncing, session.StateSyncing},
		{summary.Idle, session.StateIdle},
		{summary.Paused, session.StatePaused},
	} {
		if group.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", group.count, group.state))
		}
	}
	return fmt.Sprintf("%s: %s", summary.State, strings.Join(parts, ", "))
}

// count formats a number with a noun, adding "s" unless the number is 1.
func count(number uint64, noun string) string {
	if number == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", number, noun)
}

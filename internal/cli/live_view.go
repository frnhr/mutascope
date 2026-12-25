package cli

import (
	"context"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/frnhr/mutascope/internal/session"
)

// Terminal control sequences used by the live view.
const (
	cursorHome       = "\x1b[H"
	clearScreen      = "\x1b[2J"
	clearToLineEnd   = "\x1b[K"
	clearToScreenEnd = "\x1b[J"
	hideCursor       = "\x1b[?25l"
	showCursor       = "\x1b[?25h"
)

// resizeCheckInterval is how often the live view looks at the screen size.
const resizeCheckInterval = 200 * time.Millisecond

// liveView draws the status table on a terminal, in place, and keeps it
// fitted to the screen when the screen is resized.
type liveView struct {
	writer io.Writer
	// size returns the width and height of the screen.
	size func() (int, int)

	mutex sync.Mutex
	// tables is the latest table in every layout, the widest first. It is empty
	// before the first report.
	tables []string
	// frame is what is on the screen.
	frame string
}

// startOnFirstShow returns functions to show reports and to restore the
// screen. The screen is prepared at the first report, so that a failure
// before it, such as an unknown session, leaves the screen alone.
func (v *liveView) startOnFirstShow(ctx context.Context) (show func(session.Report) error, stop func()) {
	var stopStarted func()
	show = func(report session.Report) error {
		if stopStarted == nil {
			stopStarted = v.start(ctx)
		}
		return v.show(report)
	}
	stop = func() {
		if stopStarted != nil {
			stopStarted()
		}
	}
	return show, stop
}

// start prepares the screen and begins following its size. The returned
// function restores the screen.
func (v *liveView) start(ctx context.Context) (stop func()) {
	// A writer that fails here fails again in show, which reports it.
	_, _ = io.WriteString(v.writer, hideCursor+clearScreen)

	ctx, cancel := context.WithCancel(ctx)
	followed := make(chan struct{})
	go func() {
		defer close(followed)
		ticker := time.NewTicker(resizeCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				v.redraw()
			}
		}
	}()

	return func() {
		cancel()
		<-followed
		// The cursor rests at the end of the last line of the table.
		_, _ = io.WriteString(v.writer, "\n"+showCursor)
	}
}

// show replaces the table on the screen.
func (v *liveView) show(report session.Report) error {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.tables = []string{
		statusTable(report, fullLayout),
		statusTable(report, withoutEndpoints),
		statusTable(report, shortNames),
	}
	return v.draw()
}

// redraw fits the current table to the screen again, after a resize.
func (v *liveView) redraw() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if len(v.tables) > 0 {
		// A failed write is tried again, and reported, by the next show.
		_ = v.draw()
	}
}

// draw puts the table on the screen unless it is there already. The caller
// holds the mutex.
func (v *liveView) draw() error {
	width, height := v.size()
	// The first layout that fits, or else the last. The endpoints go first when
	// the table is too wide: the detail says what is wrong, and the endpoints
	// are the same from one draw to the next.
	table := v.tables[0]
	for _, narrower := range v.tables[1:] {
		if width <= 0 || widestLine(table) <= width-1 {
			break
		}
		table = narrower
	}
	lines := fitToScreen(table, width, height)
	// No newline after the last line: on a full screen it would scroll.
	frame := cursorHome + strings.Join(lines, clearToLineEnd+"\n") + clearToLineEnd + clearToScreenEnd
	if frame == v.frame {
		return nil
	}
	if _, err := io.WriteString(v.writer, frame); err != nil {
		return err
	}
	// Remembered only once written, so a failed frame is tried again.
	v.frame = frame
	return nil
}

// widestLine is the width of the widest line of text, in terminal cells.
func widestLine(text string) int {
	widest := 0
	for line := range strings.Lines(text) {
		widest = max(widest, runewidth.StringWidth(strings.TrimSuffix(line, "\n")))
	}
	return widest
}

// fitToScreen cuts a table to the lines that fit a screen, because a line
// that wraps or a table that scrolls cannot be redrawn in place.
//
//   - Long lines lose their end. The last column stays empty: with the
//     cursor on it, the sequence that clears the rest of a line also clears
//     the character under the cursor.
//   - A table that is too tall loses rows from the bottom, where the sessions
//     that need the least attention are, and keeps its last two lines: the
//     blank line and the summary.
//   - On a screen too short for one session row, only the summary is left.
//   - An unknown size, reported as zero, cuts nothing.
func fitToScreen(table string, width, height int) []string {
	lines := strings.Split(strings.TrimSuffix(table, "\n"), "\n")
	if width <= 0 || height <= 0 {
		return lines
	}

	// The header, one session, the blank line and the summary.
	const smallestTable = 4
	switch {
	case len(lines) <= height:
	case height >= smallestTable:
		lines = append(lines[:height-2:height-2], lines[len(lines)-2:]...)
	default:
		lines = lines[len(lines)-1:]
	}

	for index, line := range lines {
		lines[index] = runewidth.Truncate(line, width-1, "")
	}
	return lines
}

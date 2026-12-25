package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

// scriptedSource is a sessionSource whose sessions change from one List call
// to the next. When the script is used up it either fails, or ends the watch
// the way a user does: by cancelling it.
type scriptedSource struct {
	steps     [][]session.Session
	failAfter error
	interrupt context.CancelFunc
	queries   []daemon.Query
}

func (s *scriptedSource) List(ctx context.Context, query daemon.Query, _ uint64) (daemon.Snapshot, error) {
	s.queries = append(s.queries, query)
	if len(s.steps) > 0 {
		sessions := s.steps[0]
		s.steps = s.steps[1:]
		return daemon.Snapshot{Index: uint64(len(s.queries)), Sessions: sessions}, nil
	}
	if s.failAfter != nil {
		return daemon.Snapshot{}, s.failAfter
	}
	s.interrupt()
	<-ctx.Done()
	return daemon.Snapshot{}, ctx.Err()
}

func (s *scriptedSource) Close() error { return nil }

// watch runs the watch command over a script and returns its exit code and
// output.
func watch(t *testing.T, source *scriptedSource, arguments ...string) (int, string, string) {
	t.Helper()
	defaultInterval := watchInterval
	watchInterval = 0
	t.Cleanup(func() { watchInterval = defaultInterval })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	source.interrupt = cancel
	connect := func(context.Context) (sessionSource, error) { return source, nil }

	var stdout, stderr bytes.Buffer
	code := run(ctx, connect, append([]string{"watch"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestWatchPrintsEachChange(t *testing.T) {
	syncing := idleSession
	syncing.Status = session.StatusScanning

	source := &scriptedSource{steps: [][]session.Session{
		{idleSession},
		{idleSession}, // A change to a session that is not shown.
		{syncing},
	}}
	code, stdout, stderr := watch(t, source)

	want := strings.Join([]string{
		"STATE  SESSION  ALPHA       BETA            DETAIL",
		"idle   docs     /work/docs  host:/srv/docs",
		"",
		"idle: 1 idle",
		"",
		"STATE    SESSION  ALPHA       BETA            DETAIL",
		"syncing  docs     /work/docs  host:/srv/docs  scanning",
		"",
		"syncing: 1 syncing",
		"",
	}, "\n")
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}
	if code != ExitOK {
		t.Errorf("exit code = %d, want %d after an interrupt (stderr: %q)", code, ExitOK, stderr)
	}
}

func TestWatchJSONPrintsOneLinePerChange(t *testing.T) {
	source := &scriptedSource{steps: [][]session.Session{
		{idleSession},
		{idleSession},
		{idleSession, conflictedSession},
	}}
	_, stdout, _ := watch(t, source, "--json")

	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), stdout)
	}
	var states []session.State
	for _, line := range lines {
		var report struct {
			Summary session.Summary `json:"summary"`
		}
		if err := json.Unmarshal([]byte(line), &report); err != nil {
			t.Fatalf("line is not JSON: %v (%q)", err, line)
		}
		states = append(states, report.Summary.State)
	}
	if states[0] != session.StateIdle || states[1] != session.StateProblem {
		t.Errorf("summary states = %v, want idle then problem", states)
	}
}

// A problem is not a reason for watch to stop or to fail.
func TestWatchKeepsRunningOnProblems(t *testing.T) {
	source := &scriptedSource{steps: [][]session.Session{{conflictedSession}, {idleSession}}}
	code, stdout, _ := watch(t, source)
	if code != ExitOK {
		t.Errorf("exit code = %d, want %d", code, ExitOK)
	}
	if !strings.Contains(stdout, "idle: 1 idle") {
		t.Errorf("stdout = %q, want the state after the problem too", stdout)
	}
}

func TestWatchPassesSelection(t *testing.T) {
	source := &scriptedSource{}
	watch(t, source, "web")
	if got := source.queries[0]; strings.Join(got.Specifications, ",") != "web" {
		t.Errorf("query = %+v, want the session name", got)
	}
}

func TestWatchFailsWhenTheDaemonGoesAway(t *testing.T) {
	source := &scriptedSource{steps: [][]session.Session{{idleSession}}, failAfter: daemon.ErrConnectionLost}
	code, _, stderr := watch(t, source)
	if code != ExitFailure {
		t.Errorf("exit code = %d, want %d", code, ExitFailure)
	}
	if stderr != "Error: "+daemon.ErrConnectionLost.Error()+"\n" {
		t.Errorf("stderr = %q, want the connection error", stderr)
	}
}

// An interrupt while connecting ends the watch like any other interrupt.
func TestWatchInterruptedWhileConnecting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	connect := func(ctx context.Context) (sessionSource, error) {
		cancel()
		return nil, ctx.Err()
	}
	var stdout, stderr bytes.Buffer
	code := run(ctx, connect, []string{"watch"}, &stdout, &stderr)
	if code != ExitOK || stderr.Len() != 0 {
		t.Errorf("exit code = %d, stderr = %q, want %d and no error", code, stderr.String(), ExitOK)
	}
}

func TestWatchFailsWhenConnectingFails(t *testing.T) {
	connect := func(context.Context) (sessionSource, error) { return nil, daemon.ErrNotRunning }
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), connect, []string{"watch"}, &stdout, &stderr)
	if code != ExitFailure {
		t.Errorf("exit code = %d, want %d", code, ExitFailure)
	}
}

// screen is a terminal of a size that a test can change.
type screen struct {
	bytes.Buffer
	width, height int
}

func (s *screen) size() (int, int) { return s.width, s.height }

func TestLiveViewDrawsInPlace(t *testing.T) {
	terminal := &screen{width: 80, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}

	if err := view.show(session.NewReport([]session.Session{idleSession})); err != nil {
		t.Fatal(err)
	}
	want := cursorHome +
		"STATE  SESSION  ALPHA       BETA            DETAIL" + clearToLineEnd + "\n" +
		"idle   docs     /work/docs  host:/srv/docs" + clearToLineEnd + "\n" +
		clearToLineEnd + "\n" +
		"idle: 1 idle" + clearToLineEnd + clearToScreenEnd
	if terminal.String() != want {
		t.Errorf("frame = %q, want %q", terminal.String(), want)
	}

	terminal.Reset()
	if err := view.show(session.NewReport([]session.Session{idleSession})); err != nil {
		t.Fatal(err)
	}
	if terminal.Len() != 0 {
		t.Errorf("an unchanged table was drawn again: %q", terminal.String())
	}
}

// A table too wide for the screen loses its endpoints before its detail.
func TestLiveViewLeavesOutEndpointsWhenNarrow(t *testing.T) {
	report := session.NewReport([]session.Session{stagingSession})
	cases := []struct {
		width int
		want  []string
	}{
		{80, []string{
			"STATE    SESSION       ALPHA      BETA           DETAIL",
			"syncing  sync_staging  /work/api  host:/srv/api  staging-beta 7/20 files",
		}},
		{50, []string{
			"STATE    SESSION       DETAIL",
			"syncing  sync_staging  staging-beta 7/20 files",
		}},
	}
	for _, testCase := range cases {
		terminal := &screen{width: testCase.width, height: 24}
		view := &liveView{writer: terminal, size: terminal.size}
		if err := view.show(report); err != nil {
			t.Fatal(err)
		}
		lines := append(testCase.want, "", "syncing: 1 syncing")
		want := cursorHome + strings.Join(lines, clearToLineEnd+"\n") + clearToLineEnd + clearToScreenEnd
		if terminal.String() != want {
			t.Errorf("at width %d: frame = %q, want %q", testCase.width, terminal.String(), want)
		}
	}
}

// Session names stay whole while the table fits without its endpoints, because
// two names can differ only at the end.
func TestLiveViewKeepsNamesThatFit(t *testing.T) {
	first, second := idleSession, idleSession
	first.Name, second.Name = "project-documentation-extras", "project-documentation-website"
	terminal := &screen{width: 60, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}
	if err := view.show(session.NewReport([]session.Session{first, second})); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{first.Name, second.Name} {
		if !strings.Contains(terminal.String(), "idle   "+name+clearToLineEnd) {
			t.Errorf("frame = %q, want a row with the whole name %q", terminal.String(), name)
		}
	}
}

// An unnamed session's long identifier is cut when the table does not fit
// otherwise, so that it does not push DETAIL off the screen.
func TestLiveViewCutsLongSessionNamesWhenNarrow(t *testing.T) {
	unnamed := stagingSession
	unnamed.Identifier = "sync_" + strings.Repeat("x", 43)
	terminal := &screen{width: 60, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}
	if err := view.show(session.NewReport([]session.Session{unnamed})); err != nil {
		t.Fatal(err)
	}
	want := "syncing  sync_xxxxxxxxxxxxxx…  staging-beta 7/20 files"
	if !strings.Contains(terminal.String(), want+clearToLineEnd) {
		t.Errorf("frame = %q, want the row %q", terminal.String(), want)
	}
}

// Nothing is drawn, and the screen is not cleared, before the first report.
func TestLiveViewStartsOnFirstShow(t *testing.T) {
	terminal := &screen{width: 80, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}

	_, stop := view.startOnFirstShow(context.Background())
	stop()
	if terminal.Len() != 0 {
		t.Errorf("a view without reports wrote %q", terminal.String())
	}

	show, stop := view.startOnFirstShow(context.Background())
	if err := show(session.NewReport(nil)); err != nil {
		t.Fatal(err)
	}
	stop()
	if got := terminal.String(); !strings.HasPrefix(got, hideCursor+clearScreen) || !strings.HasSuffix(got, "\n"+showCursor) {
		t.Errorf("screen = %q, want it prepared, drawn and restored", got)
	}
}

func TestLiveViewRedrawsAfterResize(t *testing.T) {
	terminal := &screen{width: 6, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}
	view.redraw() // Nothing to draw yet.
	if terminal.Len() != 0 {
		t.Errorf("drew %q before the first table", terminal.String())
	}

	if err := view.show(session.NewReport(nil)); err != nil {
		t.Fatal(err)
	}
	if want := cursorHome + "No se" + clearToLineEnd + clearToScreenEnd; terminal.String() != want {
		t.Errorf("narrow frame = %q, want %q", terminal.String(), want)
	}

	terminal.Reset()
	view.redraw()
	if terminal.Len() != 0 {
		t.Errorf("redrew without a resize: %q", terminal.String())
	}

	terminal.width = 80
	view.redraw()
	if want := cursorHome + "No sessions" + clearToLineEnd + clearToScreenEnd; terminal.String() != want {
		t.Errorf("frame after widening = %q, want %q", terminal.String(), want)
	}
}

// A frame that could not be written is not taken as shown.
func TestLiveViewRetriesFailedFrame(t *testing.T) {
	writeError := errors.New("terminal gone")
	target := &flakyWriter{err: writeError}
	view := &liveView{writer: target, size: func() (int, int) { return 80, 24 }}

	if err := view.show(session.NewReport(nil)); !errors.Is(err, writeError) {
		t.Fatalf("show error = %v, want the write error", err)
	}
	target.err = nil
	if err := view.show(session.NewReport(nil)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(target.written.String(), "No sessions") {
		t.Errorf("the same table was not drawn after the failed write: %q", target.written.String())
	}
}

// flakyWriter fails while err is set.
type flakyWriter struct {
	written bytes.Buffer
	err     error
}

func (w *flakyWriter) Write(data []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	return w.written.Write(data)
}

func TestLiveViewRestoresTheScreen(t *testing.T) {
	terminal := &screen{width: 80, height: 24}
	view := &liveView{writer: terminal, size: terminal.size}

	stop := view.start(context.Background())
	if want := hideCursor + clearScreen; terminal.String() != want {
		t.Errorf("start wrote %q, want %q", terminal.String(), want)
	}
	if err := view.show(session.NewReport(nil)); err != nil {
		t.Fatal(err)
	}
	stop()
	if !strings.HasSuffix(terminal.String(), "\n"+showCursor) {
		t.Errorf("screen ends with %q, want a newline and the cursor shown", terminal.String())
	}
}

func TestFitToScreen(t *testing.T) {
	table := "HEADER\nrow one\nrow two\nrow three\n\nsummary\n"
	whole := []string{"HEADER", "row one", "row two", "row three", "", "summary"}
	cases := []struct {
		name          string
		width, height int
		want          []string
	}{
		{"fits", 80, 24, whole},
		{"exactly fits", 10, 6, whole},
		{"line as wide as the screen", 9, 6, []string{"HEADER", "row one", "row two", "row thre", "", "summary"}},
		{"too wide", 6, 24, []string{"HEADE", "row o", "row t", "row t", "", "summa"}},
		{"too tall keeps the summary", 80, 5, []string{"HEADER", "row one", "row two", "", "summary"}},
		{"room for one session", 80, 4, []string{"HEADER", "row one", "", "summary"}},
		{"too short for a session", 80, 3, []string{"summary"}},
		{"one line", 80, 1, []string{"summary"}},
		{"unknown size", 0, 0, whole},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := fitToScreen(table, testCase.width, testCase.height)
			if !slices.Equal(got, testCase.want) {
				t.Errorf("fitToScreen() = %q, want %q", got, testCase.want)
			}
			if testCase.height > 0 && len(got) > testCase.height {
				t.Errorf("%d lines on a screen of %d", len(got), testCase.height)
			}
		})
	}
}

// Width is counted in terminal cells: a wide character takes two.
func TestFitToScreenCountsCells(t *testing.T) {
	for width, want := range map[int]string{5: "東京", 4: "東", 6: "東京a"} {
		if got := fitToScreen("東京abc\n", width, 24)[0]; got != want {
			t.Errorf("at width %d: %q, want %q", width, got, want)
		}
	}
}

func TestViewReportsWriteError(t *testing.T) {
	writeError := errors.New("closed pipe")
	view := appendingView(failingWriter{writeError})
	if err := view(session.NewReport(nil)); !errors.Is(err, writeError) {
		t.Errorf("view error = %v, want the write error", err)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

// stubSource is a sessionSource that returns fixed sessions.
type stubSource struct {
	sessions  []session.Session
	listError error
	queries   []daemon.Query
	closed    bool
}

func (s *stubSource) List(_ context.Context, query daemon.Query, _ uint64) (daemon.Snapshot, error) {
	s.queries = append(s.queries, query)
	return daemon.Snapshot{Index: 1, Sessions: s.sessions}, s.listError
}

func (s *stubSource) Close() error {
	s.closed = true
	return nil
}

func (s *stubSource) connect(context.Context) (sessionSource, error) {
	return s, nil
}

// Sessions in the order a daemon returns them: by creation, not by state.
var (
	idleSession = session.Session{
		Identifier: "sync_idle",
		Name:       "docs",
		Alpha:      session.Endpoint{URL: "/work/docs"},
		Beta:       session.Endpoint{URL: "host:/srv/docs"},
		Status:     session.StatusWatching,
	}
	pausedSession = session.Session{
		Identifier: "sync_paused",
		Name:       "old",
		Alpha:      session.Endpoint{URL: "/work/old"},
		Beta:       session.Endpoint{URL: "host:/srv/old"},
		Paused:     true,
	}
	stagingSession = session.Session{
		Identifier: "sync_staging",
		Alpha:      session.Endpoint{URL: "/work/api"},
		Beta: session.Endpoint{
			URL:     "host:/srv/api",
			Staging: &session.Staging{ReceivedFiles: 7, ExpectedFiles: 20},
		},
		Status: session.StatusStagingBeta,
	}
	connectingSession = session.Session{
		Identifier: "sync_connecting",
		Name:       "far",
		Alpha:      session.Endpoint{URL: "/work/far"},
		Beta:       session.Endpoint{URL: "away:/srv/far"},
		Status:     session.StatusConnectingBeta,
	}
	conflictedSession = session.Session{
		Identifier: "sync_conflicted",
		Name:       "web",
		Alpha:      session.Endpoint{URL: "/work/web", ScanProblems: 2},
		Beta:       session.Endpoint{URL: "host:/srv/web"},
		Status:     session.StatusWatching,
		Conflicts:  1,
	}
)

func TestStatusTable(t *testing.T) {
	source := &stubSource{sessions: []session.Session{
		idleSession, pausedSession, stagingSession, connectingSession, conflictedSession,
	}}
	code, stdout, stderr := executeWith(t, source.connect, "status")

	want := strings.Join([]string{
		"STATE       SESSION       ALPHA       BETA            DETAIL",
		"problem     web           /work/web   host:/srv/web   1 conflict; 2 problems",
		"connecting  far           /work/far   away:/srv/far   connecting-beta",
		"syncing     sync_staging  /work/api   host:/srv/api   staging-beta 7/20 files",
		"idle        docs          /work/docs  host:/srv/docs",
		"paused      old           /work/old   host:/srv/old",
		"",
		"problem: 1 problem, 1 connecting, 1 syncing, 1 idle, 1 paused",
		"",
	}, "\n")
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}
	if code != ExitFindings {
		t.Errorf("exit code = %d, want %d because a session has a problem", code, ExitFindings)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if !source.closed {
		t.Error("the daemon connection was not closed")
	}
}

func TestStatusWithoutProblemsExitsOK(t *testing.T) {
	source := &stubSource{sessions: []session.Session{idleSession, stagingSession, pausedSession}}
	code, stdout, _ := executeWith(t, source.connect, "status")
	if code != ExitOK {
		t.Errorf("exit code = %d, want %d", code, ExitOK)
	}
	if !strings.HasSuffix(stdout, "\nsyncing: 1 syncing, 1 idle, 1 paused\n") {
		t.Errorf("stdout = %q, want it to end with the summary line", stdout)
	}
}

// A session that reconnects after a failure is a finding, and its detail says
// both that it is connecting and what failed.
func TestStatusOfReconnectingSession(t *testing.T) {
	reconnecting := session.Session{
		Name:      "far",
		Alpha:     session.Endpoint{URL: "/work/far"},
		Beta:      session.Endpoint{URL: "host:/srv/far"},
		Status:    session.StatusConnectingBeta,
		LastError: "unable to connect to beta",
	}
	source := &stubSource{sessions: []session.Session{reconnecting}}
	code, stdout, _ := executeWith(t, source.connect, "status")
	if code != ExitFindings {
		t.Errorf("exit code = %d, want %d", code, ExitFindings)
	}
	if !strings.Contains(stdout, "problem  far      /work/far  host:/srv/far  connecting-beta; last error: unable to connect to beta\n") {
		t.Errorf("stdout = %q, want a problem row that says it is connecting, and the last error", stdout)
	}
}

func TestStatusWithoutSessions(t *testing.T) {
	source := &stubSource{}
	code, stdout, _ := executeWith(t, source.connect, "status")
	if code != ExitOK {
		t.Errorf("exit code = %d, want %d", code, ExitOK)
	}
	if stdout != "No sessions\n" {
		t.Errorf("stdout = %q, want %q", stdout, "No sessions\n")
	}

	_, stdout, _ = executeWith(t, source.connect, "status", "--json")
	var report session.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	if report.Summary.State != session.StateNone {
		t.Errorf("JSON summary state = %q, want %q", report.Summary.State, session.StateNone)
	}
}

// Text from outside must not reach the terminal as control characters.
func TestStatusTableEscapesControlCharacters(t *testing.T) {
	hostile := session.Session{
		Name:      "web",
		Alpha:     session.Endpoint{URL: "/work/a\tb\nproblem  fake  row"},
		Beta:      session.Endpoint{URL: "host:/srv/\x1b[2Jweb"},
		Status:    session.StatusDisconnected,
		LastError: "failed\r\x1b[31mred\u202e",
	}
	source := &stubSource{sessions: []session.Session{hostile}}
	_, stdout, _ := executeWith(t, source.connect, "status")

	want := strings.Join([]string{
		`STATE    SESSION  ALPHA                           BETA                  DETAIL`,
		`problem  web      /work/a\tb\nproblem  fake  row  host:/srv/\x1b[2Jweb  failed\r\x1b[31mred\u202e`,
		"",
		"problem: 1 problem",
		"",
	}, "\n")
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}

	// JSON is for programs and keeps the original values.
	_, stdout, _ = executeWith(t, source.connect, "status", "--json")
	var report session.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	if got := report.Sessions[0].LastError; got != hostile.LastError {
		t.Errorf("JSON lastError = %q, want the original %q", got, hostile.LastError)
	}
}

func TestStatusErrorEscapesControlCharacters(t *testing.T) {
	source := &stubSource{listError: errors.New("no session named \"a\x1b[2Jb\"")}
	_, _, stderr := executeWith(t, source.connect, "status", "a\x1b[2Jb")
	if want := "Error: no session named \"a\\x1b[2Jb\"\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
}

// Columns are aligned by terminal cells, not by characters or bytes.
func TestAlignColumnsUsesCellWidth(t *testing.T) {
	got := alignColumns([][]string{
		{"NAME", "PATH", "END"},
		{"東京", "/a", "x"},         // Two cells per character.
		{"cafe\u0301", "/b", "y"}, // A combining accent takes no cell.
		{"plain", "/c", ""},
	})
	want := strings.Join([]string{
		"NAME   PATH  END",
		"東京   /a    x",
		"cafe\u0301   /b    y",
		"plain  /c",
		"",
	}, "\n")
	if got != want {
		t.Errorf("alignColumns() =\n%s\nwant\n%s", got, want)
	}
}

func TestStatusJSON(t *testing.T) {
	source := &stubSource{sessions: []session.Session{idleSession, conflictedSession}}
	code, stdout, _ := executeWith(t, source.connect, "status", "--json")
	if code != ExitFindings {
		t.Errorf("exit code = %d, want %d", code, ExitFindings)
	}

	var report struct {
		Summary  session.Summary `json:"summary"`
		Sessions []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if want := (session.Summary{State: session.StateProblem, Problem: 1, Idle: 1}); report.Summary != want {
		t.Errorf("summary = %+v, want %+v", report.Summary, want)
	}
	if len(report.Sessions) != 2 || report.Sessions[0].Name != "web" || report.Sessions[0].State != "problem" {
		t.Errorf("sessions = %+v, want the problem session first", report.Sessions)
	}
}

func TestStatusJSONWithoutSessions(t *testing.T) {
	source := &stubSource{}
	_, stdout, _ := executeWith(t, source.connect, "status", "--json")
	if !strings.Contains(stdout, `"sessions": []`) {
		t.Errorf("stdout = %q, want an empty sessions array, not null", stdout)
	}
}

func TestStatusPassesSelection(t *testing.T) {
	source := &stubSource{}
	executeWith(t, source.connect, "status", "web", "api")
	executeWith(t, source.connect, "status", "--label-selector", "host=c1")

	byName, byLabel := source.queries[0], source.queries[1]
	if strings.Join(byName.Specifications, ",") != "web,api" || byName.LabelSelector != "" {
		t.Errorf("query by name = %+v", byName)
	}
	if len(byLabel.Specifications) != 0 || byLabel.LabelSelector != "host=c1" {
		t.Errorf("query by label = %+v", byLabel)
	}
}

func TestStatusFailures(t *testing.T) {
	notRunning := func(context.Context) (sessionSource, error) { return nil, daemon.ErrNotRunning }
	listFails := (&stubSource{listError: errors.New("unable to locate requested sessions")}).connect

	cases := []struct {
		name    string
		connect connector
		want    string
	}{
		{"daemon not running", notRunning, daemon.ErrNotRunning.Error()},
		{"list fails", listFails, "unable to locate requested sessions"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			code, stdout, stderr := executeWith(t, testCase.connect, "status")
			if code != ExitFailure {
				t.Errorf("exit code = %d, want %d", code, ExitFailure)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if stderr != "Error: "+testCase.want+"\n" {
				t.Errorf("stderr = %q, want the error %q", stderr, testCase.want)
			}
		})
	}
}

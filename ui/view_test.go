package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

func TestNewViewOfSessions(t *testing.T) {
	got := newView(daemon.Update{Sessions: []session.Session{
		{
			Name:   "docs",
			Alpha:  session.Endpoint{URL: "/work/docs"},
			Beta:   session.Endpoint{URL: "host:/srv/docs"},
			Status: session.StatusWatching,
		},
		{
			Identifier: "sync_unnamed",
			Alpha:      session.Endpoint{URL: "/work/web"},
			Beta:       session.Endpoint{URL: "host:/srv/web"},
			Status:     session.StatusWatching,
			Conflicts:  2,
		},
		{Name: "old", Paused: true},
	}})

	want := view{
		State: "problem",
		Counts: []stateCount{
			{"problem", 1},
			{"idle", 1},
			{"paused", 1},
		},
		Sessions: []sessionRow{
			{Name: "sync_unnamed", State: "problem", Alpha: "/work/web", Beta: "host:/srv/web", Detail: "2 conflicts"},
			{Name: "docs", State: "idle", Alpha: "/work/docs", Beta: "host:/srv/docs"},
			{Name: "old", State: "paused"},
		},
		tooltip: "Mutascope: problem: 1 problem, 1 idle, 1 paused",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("newView() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestNewViewWithoutSessions(t *testing.T) {
	got := newView(daemon.Update{})
	want := view{
		State:    "none",
		Counts:   []stateCount{},
		Sessions: []sessionRow{},
		tooltip:  "Mutascope: none",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("newView() =\n%+v\nwant\n%+v", got, want)
	}
}

// Paused sessions are listed, but the summary is the one of no sessions.
func TestNewViewOfPausedSessions(t *testing.T) {
	got := newView(daemon.Update{Sessions: []session.Session{{Name: "old", Paused: true}}})
	want := view{
		State:    "none",
		Counts:   []stateCount{{"paused", 1}},
		Sessions: []sessionRow{{Name: "old", State: "paused"}},
		tooltip:  "Mutascope: none: 1 paused",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("newView() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestNewViewWhenUnavailable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"no daemon", daemon.ErrNotRunning, "Mutagen daemon not running"},
		{"daemon went away", daemon.ErrConnectionLost, "Mutagen daemon not running"},
		{
			"another Mutagen version",
			&daemon.VersionMismatchError{Daemon: "0.19.0", Built: "0.18.1"},
			"Mutagen 0.19.0 daemon, needs 0.18.1",
		},
		{"anything else, first line", errors.New("unable to list sessions\ndetails"), "unable to list sessions"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := newView(daemon.Update{Err: testCase.err})
			if got.State != stateUnavailable || got.Message != testCase.want {
				t.Errorf("state = %q, message = %q, want unavailable and %q", got.State, got.Message, testCase.want)
			}
			if got.tooltip != "Mutascope: "+testCase.want {
				t.Errorf("tooltip = %q", got.tooltip)
			}
		})
	}
}

// Text that changes direction, or is not printable, reaches the front end
// escaped.
func TestNewViewEscapesUntrustedText(t *testing.T) {
	got := newView(daemon.Update{Sessions: []session.Session{{
		Name:      "we\u202eb",
		Alpha:     session.Endpoint{URL: "/work/a\nb"},
		Beta:      session.Endpoint{URL: "host:/root/\u202ecod.exe"},
		Status:    session.StatusDisconnected,
		LastError: "failed\x1b[2J",
	}}})
	want := sessionRow{
		Name:   `we\u202eb`,
		State:  "problem",
		Alpha:  `/work/a\nb`,
		Beta:   `host:/root/\u202ecod.exe`,
		Detail: `failed\x1b[2J`,
	}
	if got.Sessions[0] != want {
		t.Errorf("row = %+v, want %+v", got.Sessions[0], want)
	}

	unavailable := newView(daemon.Update{Err: errors.New("bad \u202e error")})
	if want := `bad \u202e error`; unavailable.Message != want || unavailable.tooltip != "Mutascope: "+want {
		t.Errorf("message = %q, tooltip = %q, want %q in both", unavailable.Message, unavailable.tooltip, want)
	}
}

// The front end reads lists without checking for null.
func TestViewJSONHasNoNullLists(t *testing.T) {
	for name, update := range map[string]daemon.Update{
		"no sessions": {},
		"unavailable": {Err: daemon.ErrNotRunning},
	} {
		encoded, err := json.Marshal(newView(update))
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		for _, list := range []string{"counts", "sessions"} {
			if _, isList := decoded[list].([]any); !isList {
				t.Errorf("%s: %q is %v, want a list", name, list, decoded[list])
			}
		}
		if _, leaked := decoded["tooltip"]; leaked {
			t.Errorf("%s: the tooltip is part of the JSON", name)
		}
	}
}

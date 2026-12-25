package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
	"github.com/frnhr/mutascope/internal/session"
)

// testViewer knows one server by name and uses /home/dev as home directory.
func testViewer() viewer {
	return viewer{
		home: "/home/dev",
		locate: func(endpoint session.Endpoint) server.Server {
			switch endpoint.Host {
			case "":
				return server.ThisComputer
			case "192.0.2.10":
				return server.Server{Name: "web", Address: "dev@192.0.2.10"}
			default:
				return server.Server{Name: endpoint.Host, Address: endpoint.Host}
			}
		},
	}
}

func remote(host, path string) session.Endpoint {
	return session.Endpoint{Protocol: session.ProtocolSSH, Host: host, Path: path}
}

func local(path string) session.Endpoint {
	return session.Endpoint{Protocol: session.ProtocolLocal, Path: path}
}

func TestView(t *testing.T) {
	shop := map[string]string{session.SyncLabel: "shop"}
	got := testViewer().view(daemon.Update{Sessions: []session.Session{
		{Identifier: "sync_docs", Name: "docs", Alpha: local("/work/docs"), Beta: remote("Alpha", "/srv/docs"), Status: session.StatusWatching},
		{Identifier: "sync_code", Name: "shop-code", Labels: shop, Alpha: local("/home/dev/shop"), Beta: remote("192.0.2.10", "/srv/shop"), Status: session.StatusWatching},
		{Identifier: "sync_media", Name: "shop-media", Labels: shop, Alpha: local("/home/dev/shop/media"), Beta: remote("192.0.2.10", "/srv/shop/media"), Mode: session.ModeOneWaySafe, Status: session.StatusWatching, Conflicts: 2},
		{Identifier: "sync_old", Alpha: local("/home/dev"), Beta: local("/backup"), Paused: true},
	}})

	want := view{
		State:   "problem",
		Mutagen: daemon.MutagenVersion,
		Counts:  []stateCount{{"problem", 1}, {"idle", 1}, {"paused", 1}},
		Servers: []serverRow{
			{Name: "Alpha", Address: "Alpha", State: "idle", Count: 1},
			{Name: "web", Address: "dev@192.0.2.10", State: "problem", Count: 1},
			{Name: "This computer", State: "none", Count: 1},
		},
		Syncs: []syncRow{
			{ID: "shop", Name: "shop", State: "problem", Detail: "shop-media: 2 conflicts", Servers: []string{"web"}, Sessions: []sessionRow{
				{Name: "shop-media", State: "problem", Detail: "2 conflicts", Alpha: place{"This computer", tilde("shop", "media"), true}, Beta: place{"web", "/srv/shop/media", false}, OneWay: true},
				{Name: "shop-code", State: "idle", Alpha: place{"This computer", tilde("shop"), true}, Beta: place{"web", "/srv/shop", false}},
			}},
			{ID: "sync_docs", Name: "docs", State: "idle", Servers: []string{"Alpha"}, Sessions: []sessionRow{
				{Name: "docs", State: "idle", Alpha: place{"This computer", "/work/docs", true}, Beta: place{"Alpha", "/srv/docs", false}},
			}},
			{ID: "sync_old", Name: "sync_old", State: "paused", Servers: []string{"This computer"}, Sessions: []sessionRow{
				{Name: "sync_old", State: "paused", Alpha: place{"This computer", "~", true}, Beta: place{"This computer", "/backup", true}},
			}},
		},
		tooltip: "Mutascope: problem: 1 problem, 1 idle, 1 paused",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view() =\n%+v\nwant\n%+v", got, want)
	}
}

// A server with syncs of two users is one server.
func TestViewKnowsServersByName(t *testing.T) {
	viewer := testViewer()
	viewer.locate = func(endpoint session.Endpoint) server.Server {
		if endpoint.Host == "" {
			return server.ThisComputer
		}
		return server.Server{Name: "web", Address: endpoint.User + "@192.0.2.10"}
	}
	first, second := remote("web", "/a"), remote("web", "/b")
	first.User, second.User = "dev", "root"
	got := viewer.view(daemon.Update{Sessions: []session.Session{
		{Identifier: "sync_1", Alpha: local("/a"), Beta: first, Status: session.StatusWatching},
		{Identifier: "sync_2", Alpha: local("/b"), Beta: second, Status: session.StatusScanning},
	}})
	want := []serverRow{{Name: "web", Address: "root@192.0.2.10", State: "syncing", Count: 2}}
	if !reflect.DeepEqual(got.Servers, want) {
		t.Errorf("Servers = %+v, want %+v", got.Servers, want)
	}
}

func TestViewWithoutSessions(t *testing.T) {
	got := testViewer().view(daemon.Update{})
	if got.State != "none" || got.tooltip != "Mutascope: none" || len(got.Syncs) != 0 || len(got.Servers) != 0 {
		t.Errorf("view() = %+v, want the state none and nothing else", got)
	}
}

// tilde is a path in the home directory, as this system writes it.
func tilde(parts ...string) string {
	return filepath.Join(append([]string{"~"}, parts...)...)
}

func TestShorten(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "dev")
	for path, want := range map[string]string{
		home:                         "~",
		filepath.Join(home, "notes"): tilde("notes"),
		home + "eloper":              home + "eloper",
		"/work":                      "/work",
	} {
		if got := shorten(path, home); got != want {
			t.Errorf("shorten(%q) = %q, want %q", path, got, want)
		}
	}
	if got := shorten("/work", ""); got != "/work" {
		t.Errorf("shorten without a home directory = %q, want the path", got)
	}
}

func TestViewWhenUnavailable(t *testing.T) {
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
			got := testViewer().view(daemon.Update{Err: testCase.err})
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
func TestViewEscapesUntrustedText(t *testing.T) {
	got := testViewer().view(daemon.Update{Sessions: []session.Session{{
		Identifier: "sync_1",
		Name:       "we\u202eb",
		Alpha:      local("/work/a\nb"),
		Beta:       remote("ho\u202est", "/root/\u202ecod.exe"),
		Status:     session.StatusDisconnected,
		LastError:  "failed\x1b[2J",
	}}})
	name, detail := `we\u202eb`, `failed\x1b[2J`
	want := syncRow{ID: "sync_1", Name: name, State: "problem", Detail: detail, Servers: []string{`ho\u202est`}, Sessions: []sessionRow{{
		Name:   name,
		State:  "problem",
		Detail: detail,
		Alpha:  place{"This computer", `/work/a\nb`, true},
		Beta:   place{`ho\u202est`, `/root/\u202ecod.exe`, false},
	}}}
	if !reflect.DeepEqual(got.Syncs[0], want) {
		t.Errorf("sync = %+v, want %+v", got.Syncs[0], want)
	}
	if got.Servers[0].Name != `ho\u202est` || got.Servers[0].Address != `ho\u202est` {
		t.Errorf("server = %+v, want its name and address escaped", got.Servers[0])
	}

	unavailable := testViewer().view(daemon.Update{Err: errors.New("bad \u202e error")})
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
		encoded, err := json.Marshal(testViewer().view(update))
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		for _, list := range []string{"counts", "servers", "syncs"} {
			if _, isList := decoded[list].([]any); !isList {
				t.Errorf("%s: %q is %v, want a list", name, list, decoded[list])
			}
		}
		if _, leaked := decoded["tooltip"]; leaked {
			t.Errorf("%s: the tooltip is part of the JSON", name)
		}
	}
}

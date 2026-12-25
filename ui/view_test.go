package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
	"github.com/frnhr/mutascope/internal/session"
)

// testViewer knows one server by name and uses /home/dev as home directory.
func testViewer() viewer {
	return viewerWith(func(endpoint session.Endpoint) server.Server {
		switch endpoint.Host {
		case "":
			return server.ThisComputer
		case "192.0.2.10":
			return server.Server{ID: "ssh web", Name: "web", Address: "dev@192.0.2.10"}
		default:
			return server.Server{ID: "ssh " + endpoint.Host, Name: endpoint.Host, Address: endpoint.Host}
		}
	})
}

// loadedViewer is a testViewer that has asked for its servers.
func loadedViewer() viewer {
	loaded := testViewer()
	loaded.server = loaded.locate(nil)
	return loaded
}

func viewerWith(find func(session.Endpoint) server.Server) viewer {
	return viewer{
		home:   homePath(),
		locate: func([]session.Endpoint) func(session.Endpoint) server.Server { return find },
	}
}

func remote(host, path string) session.Endpoint {
	return session.Endpoint{Protocol: session.ProtocolSSH, Host: host, Path: path}
}

func local(path string) session.Endpoint {
	return session.Endpoint{Protocol: session.ProtocolLocal, Path: path}
}

func here(path string) place {
	return place{ServerID: "local", Server: "This computer", Path: path, Local: true}
}

func there(server, path string) place {
	return place{ServerID: "ssh " + server, Server: server, Path: path}
}

// row fills in the mode, and the lists that are empty but never null.
func row(filled sessionRow) sessionRow {
	filled.Conflicts.Named, filled.Problems.Named = []finding{}, []finding{}
	filled.Ignores = []string{}
	if filled.Facts == nil {
		filled.Facts = []string{string(session.ModeTwoWaySafe)}
	}
	return filled
}

func TestView(t *testing.T) {
	shop := map[string]string{session.SyncLabel: "shop"}
	got := testViewer().view(daemon.Update{Sessions: []session.Session{
		{Identifier: "sync_docs", Name: "docs", Alpha: local("/work/docs"), Beta: remote("Alpha", "/srv/docs"), Mode: session.ModeTwoWaySafe, Status: session.StatusWatching},
		{Identifier: "sync_code", Name: "shop-code", Labels: shop, Alpha: local(homePath("shop")), Beta: remote("192.0.2.10", "/srv/shop"), Mode: session.ModeTwoWaySafe, Status: session.StatusWatching},
		{Identifier: "sync_media", Name: "shop-media", Labels: shop, Alpha: local(homePath("shop", "media")), Beta: remote("192.0.2.10", "/srv/shop/media"), Mode: session.ModeOneWaySafe, Status: session.StatusWatching, Conflicts: 2},
		{Identifier: "sync_old", Alpha: local(homePath()), Beta: local("/backup"), Mode: session.ModeTwoWaySafe, Paused: true},
	}})

	want := view{
		State:   "problem",
		Mutagen: daemon.MutagenVersion,
		Counts:  []stateCount{{"problem", 1}, {"idle", 1}, {"paused", 1}},
		Servers: []serverRow{
			{ID: "ssh Alpha", Name: "Alpha", Address: "Alpha", State: "idle", Count: 1},
			{ID: "ssh web", Name: "web", Address: "dev@192.0.2.10", State: "problem", Count: 1},
			{ID: "local", Name: "This computer", State: "none", Count: 1},
		},
		Syncs: []syncRow{
			{ID: "label:shop", Name: "shop", State: "problem", Detail: "shop-media: 2 conflicts", Servers: []string{"ssh web"}, Sessions: []sessionRow{
				row(sessionRow{ID: "sync_media", Name: "shop-media", State: "problem", Detail: "2 conflicts", Alpha: here(tilde("shop", "media")), Beta: there("web", "/srv/shop/media"), OneWay: true, Conflicts: findings{Total: 2}, Facts: []string{"one-way-safe"}}),
				row(sessionRow{ID: "sync_code", Name: "shop-code", State: "idle", Alpha: here(tilde("shop")), Beta: there("web", "/srv/shop")}),
			}},
			{ID: "session:sync_docs", Name: "docs", State: "idle", Servers: []string{"ssh Alpha"}, Sessions: []sessionRow{
				row(sessionRow{ID: "sync_docs", Name: "docs", State: "idle", Alpha: here("/work/docs"), Beta: there("Alpha", "/srv/docs")}),
			}},
			{ID: "session:sync_old", Name: "sync_old", State: "paused", Servers: []string{"local"}, Sessions: []sessionRow{
				row(sessionRow{ID: "sync_old", Name: "sync_old", State: "paused", Alpha: here("~"), Beta: here("/backup")}),
			}},
		},
		tooltip: "Mutascope: problem: 1 problem, 1 idle, 1 paused",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestViewOfSessionInFull(t *testing.T) {
	alpha, beta := local("/work/docs"), remote("192.0.2.10", "/srv/docs")
	alpha.Connected, alpha.Scanned, alpha.Files, alpha.TotalFileSize = true, true, 3, 2048
	alpha.ScanProblems, alpha.NamedProblems = 1, []session.Problem{{Path: "raw\n", Error: "denied\x1b"}}
	beta.TransitionProblems, beta.NamedProblems = 11, []session.Problem{{Path: "", Error: "read-only"}}
	one := func(path string, kind session.ChangeKind) []session.Change {
		return []session.Change{{Path: path, Kind: kind}}
	}
	got := loadedViewer().session(session.Session{
		Identifier: "sync_1", Name: "docs", Alpha: alpha, Beta: beta, Mode: session.ModeTwoWaySafe,
		Status: session.StatusScanning, LastError: "failed\nin detail",
		Conflicts: 14, NamedConflicts: []session.Conflict{
			{Path: "a\u202eb", Alpha: one("a\u202eb", session.ChangeUnchanged), Beta: one("a\u202eb", session.ChangeDeleted)},
			{Path: "", Alpha: append(one("x", session.ChangeCreated), one("y", session.ChangeCreated)...), Beta: one("", session.ChangeCreated)},
			{Path: "p", Alpha: one("p", session.ChangeChanged), Beta: one("p/child", session.ChangeCreated)},
			{Path: "folder", Alpha: one("folder", session.ChangeUnknown), Beta: one("folder", session.ChangeChanged)},
		},
		IgnoreVCS: true, Ignores: []string{"node_modules", "a\tb"}, IgnoreSyntax: "docker",
		Created: time.Date(2026, time.December, 9, 12, 0, 0, 0, time.Local),
	}, nil)
	want := sessionRow{
		ID:       "sync_1",
		Name:     "docs",
		State:    "problem",
		Detail:   "failed; 14 conflicts; 12 problems",
		Activity: "scanning",
		Alpha:    place{ServerID: "local", Server: "This computer", Path: "/work/docs", Local: true, Connected: true, Scanned: true, Files: 3, Size: 2048},
		Beta:     there("web", "/srv/docs"),
		Error:    "failed",
		Conflicts: findings{Total: 14, Named: []finding{
			{`a\u202eb`, "unchanged here, deleted on web"},
			{"(the whole folder)", "2 changes here, created on web"},
			{"p", "changed here, child created on web"},
			{"folder", "changed on web"},
		}},
		Problems: findings{Total: 12, Named: []finding{
			{`raw\n`, `denied\x1b, here`},
			{"(the whole folder)", "read-only, on web"},
		}},
		Ignores: []string{"version control folders", "node_modules", `a\tb`},
		Facts:   []string{"two-way-safe", "Docker ignore rules", "since 9 December 2026"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("session() =\n%+v\nwant\n%+v", got, want)
	}
}

// Two places on one server are told apart by their paths.
func TestViewOfConflictOnOneServer(t *testing.T) {
	got := loadedViewer().session(session.Session{
		Alpha: local("/a"), Beta: local("/b"), Status: session.StatusWatching, Conflicts: 1,
		NamedConflicts: []session.Conflict{{
			Path:  "file",
			Alpha: []session.Change{{Path: "file", Kind: session.ChangeChanged}},
			Beta:  []session.Change{{Path: "file", Kind: session.ChangeCreated}},
		}},
	}, nil)
	if want := "changed in /a, created in /b"; got.Conflicts.Named[0].Text != want {
		t.Errorf("text = %q, want %q", got.Conflicts.Named[0].Text, want)
	}
}

// So are two users of one server, whose paths can be the same.
func TestViewOfConflictBetweenUsers(t *testing.T) {
	viewer := viewerWith(func(endpoint session.Endpoint) server.Server {
		return server.Server{ID: "ssh web", Name: "web", Address: endpoint.User + "@web"}
	})
	viewer.server = viewer.locate(nil)
	alpha, beta := remote("web", "~/repo"), remote("web", "~/repo")
	alpha.User, beta.User = "alice", "bob"
	beta.ScanProblems, beta.NamedProblems = 1, []session.Problem{{Path: "file", Error: "denied"}}
	got := viewer.session(session.Session{Alpha: alpha, Beta: beta, Status: session.StatusWatching}, nil)
	if want := "denied, on bob@web"; got.Problems.Named[0].Text != want || got.Alpha.Server != "alice@web" {
		t.Errorf("text = %q, alpha = %q, want %q and alice@web", got.Problems.Named[0].Text, got.Alpha.Server, want)
	}
}

// A server with syncs of two users is one server, and two servers with one
// name are two.
func TestViewKeepsServersApart(t *testing.T) {
	viewer := viewerWith(func(endpoint session.Endpoint) server.Server {
		switch endpoint.Protocol {
		case session.ProtocolLocal:
			return server.ThisComputer
		case session.ProtocolDocker:
			return server.Server{ID: "docker web", Name: "web", Address: "docker"}
		default:
			return server.Server{ID: "ssh web", Name: "web", Address: endpoint.User + "@192.0.2.10"}
		}
	})
	first, second, container := remote("web", "/a"), remote("web", "/b"), remote("web", "/c")
	first.User, second.User, container.Protocol = "root", "dev", session.ProtocolDocker
	got := viewer.view(daemon.Update{Sessions: []session.Session{
		{Identifier: "sync_1", Alpha: local("/a"), Beta: first, Status: session.StatusWatching},
		{Identifier: "sync_2", Alpha: local("/b"), Beta: second, Status: session.StatusScanning},
		{Identifier: "sync_4", Alpha: first, Beta: second, Status: session.StatusWatching},
		{Identifier: "sync_3", Alpha: local("/c"), Beta: container, Status: session.StatusWatching},
	}})
	want := []serverRow{
		{ID: "ssh web", Name: "web (dev@192.0.2.10, root@192.0.2.10)", Address: "dev@192.0.2.10, root@192.0.2.10", State: "syncing", Count: 3},
		{ID: "docker web", Name: "web (docker)", Address: "docker", State: "idle", Count: 1},
	}
	if !reflect.DeepEqual(got.Servers, want) {
		t.Errorf("Servers = %+v, want %+v", got.Servers, want)
	}
	if between := got.Syncs[2]; between.ID != "session:sync_4" || !slices.Equal(between.Servers, []string{"ssh web"}) {
		t.Errorf("a sync between two users of a server = %+v, want the server once", between)
	}
	if name := got.Syncs[3].Sessions[0].Beta.Server; name != "web (docker)" {
		t.Errorf("the server of a session is %q, want the name in the list", name)
	}
}

func TestViewWithoutSessions(t *testing.T) {
	got := testViewer().view(daemon.Update{})
	if got.State != "none" || got.tooltip != "Mutascope: none" || len(got.Syncs) != 0 || len(got.Servers) != 0 {
		t.Errorf("view() = %+v, want the state none and nothing else", got)
	}
}

// homePath is a path in the home directory of testViewer.
func homePath(parts ...string) string {
	return filepath.Join(append([]string{string(filepath.Separator), "home", "dev"}, parts...)...)
}

// tilde is such a path as the view shows it.
func tilde(parts ...string) string {
	return filepath.Join(append([]string{"~"}, parts...)...)
}

func TestShorten(t *testing.T) {
	home := homePath()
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
		Mode:       session.ModeTwoWaySafe,
	}}})
	name, detail := `we\u202eb`, `failed\x1b[2J`
	want := syncRow{ID: "session:sync_1", Name: name, State: "problem", Detail: detail, Servers: []string{`ssh ho\u202est`}, Sessions: []sessionRow{row(sessionRow{
		ID:       "sync_1",
		Name:     name,
		State:    "problem",
		Detail:   detail,
		Activity: "disconnected",
		Alpha:    here(`/work/a\nb`),
		Beta:     there(`ho\u202est`, `/root/\u202ecod.exe`),
		Error:    detail,
	})}}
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

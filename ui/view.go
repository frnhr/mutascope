package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
	"github.com/frnhr/mutascope/internal/session"
)

// stateUnavailable is the view's state when the sessions cannot be read. The
// other states are the session states.
const stateUnavailable = "unavailable"

// view is everything the front end draws, in the window and in the dropdown.
// Its JSON form is the contract with frontend/*.js.
//
// Names, paths and messages come from outside Mutascope. They are stored here
// already escaped with session.Printable, so that no text can, for example,
// show a file name back to front.
type view struct {
	// State is the summary state, which is "none" without syncs that are not
	// paused, or stateUnavailable.
	State string `json:"state"`
	// Message says why the state is unavailable. It is empty otherwise.
	Message string `json:"message"`
	// Mutagen is the Mutagen version that Mutascope works with.
	Mutagen string `json:"mutagen"`
	// Counts are the sync counts per state, worst first, without zeros.
	Counts []stateCount `json:"counts"`
	// Servers are the servers of the syncs, by name.
	Servers []serverRow `json:"servers"`
	// Syncs are all syncs, worst first.
	Syncs []syncRow `json:"syncs"`

	// tooltip is the text for the tray icon. The front end does not get it.
	tooltip string
}

type stateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type serverRow struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	State   string `json:"state"`
	Count   int    `json:"count"`
}

type syncRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	// Servers are the names of the sync's servers.
	Servers  []string     `json:"servers"`
	Sessions []sessionRow `json:"sessions"`
}

type sessionRow struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Alpha  place  `json:"alpha"`
	Beta   place  `json:"beta"`
	OneWay bool   `json:"oneWay"`
}

// place is one side of a session.
type place struct {
	Server string `json:"server"`
	Path   string `json:"path"`
	// Local means the place is on this computer.
	Local bool `json:"local"`
}

// viewer turns follower updates into views.
type viewer struct {
	// locate finds the server of an endpoint.
	locate func(session.Endpoint) server.Server
	// home is the home directory on this computer. Paths in it start with ~.
	home string
}

// view turns a follower update into a view.
func (v viewer) view(update daemon.Update) view {
	result := view{
		Mutagen: session.Printable(daemon.MutagenVersion),
		Counts:  []stateCount{},
		Servers: []serverRow{},
		Syncs:   []syncRow{},
	}
	if update.Err != nil {
		result.State = stateUnavailable
		result.Message = session.Printable(unavailableMessage(update.Err))
		result.tooltip = "Mutascope: " + result.Message
		return result
	}

	syncs := session.GroupSyncs(update.Sessions)
	summary := session.Summarize(syncs)
	result.State = string(summary.State)
	result.tooltip = "Mutascope: " + summary.String()
	for _, group := range []stateCount{
		{string(session.StateProblem), summary.Problem},
		{string(session.StateConnecting), summary.Connecting},
		{string(session.StateSyncing), summary.Syncing},
		{string(session.StateIdle), summary.Idle},
		{string(session.StatePaused), summary.Paused},
	} {
		if group.Count > 0 {
			result.Counts = append(result.Counts, group)
		}
	}

	for _, sync := range syncs {
		row := syncRow{
			ID:       sync.ID,
			Name:     session.Printable(sync.Name),
			State:    string(sync.State()),
			Detail:   session.Printable(sync.Detail()),
			Servers:  []string{},
			Sessions: []sessionRow{},
		}
		for _, found := range v.servers(sync) {
			row.Servers = append(row.Servers, session.Printable(found.Name))
		}
		for _, item := range sync.Sessions {
			row.Sessions = append(row.Sessions, sessionRow{
				Name:   session.Printable(item.Label()),
				State:  string(item.State()),
				Detail: session.Printable(item.Detail()),
				Alpha:  v.place(item.Alpha),
				Beta:   v.place(item.Beta),
				OneWay: item.Mode.OneWay(),
			})
		}
		result.Syncs = append(result.Syncs, row)
	}
	result.Servers = v.serverRows(syncs)
	return result
}

// servers are the servers that a sync's sessions synchronize with. A sync
// between folders of this computer has server.ThisComputer.
func (v viewer) servers(sync session.Sync) []server.Server {
	var servers []server.Server
	for _, item := range sync.Sessions {
		for _, endpoint := range []session.Endpoint{item.Alpha, item.Beta} {
			found := v.locate(endpoint)
			known := slices.ContainsFunc(servers, func(other server.Server) bool { return other.Name == found.Name })
			if found != server.ThisComputer && !known {
				servers = append(servers, found)
			}
		}
	}
	if servers == nil {
		return []server.Server{server.ThisComputer}
	}
	return servers
}

func (v viewer) place(endpoint session.Endpoint) place {
	found := v.locate(endpoint)
	path, local := endpoint.Path, found == server.ThisComputer
	if local {
		path = shorten(path, v.home)
	}
	return place{Server: session.Printable(found.Name), Path: session.Printable(path), Local: local}
}

// shorten writes a path in the home directory with ~.
func shorten(path, home string) string {
	if home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, inside := strings.CutPrefix(path, home+string(filepath.Separator)); inside {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// serverRows returns the servers of all syncs. They are ordered by name, with
// this computer last, so that they keep their places when states change.
//
// A server is known by its name. It can have syncs of several users; the
// address is the one of the first.
func (v viewer) serverRows(syncs []session.Sync) []serverRow {
	addresses := map[string]string{}
	members := map[string][]session.Sync{}
	for _, sync := range syncs {
		for _, found := range v.servers(sync) {
			if _, known := addresses[found.Name]; !known {
				addresses[found.Name] = found.Address
			}
			members[found.Name] = append(members[found.Name], sync)
		}
	}

	names := slices.SortedFunc(maps.Keys(members), func(first, second string) int {
		return cmp.Or(
			compareBool(first == server.ThisComputer.Name, second == server.ThisComputer.Name),
			cmp.Compare(strings.ToLower(first), strings.ToLower(second)),
			cmp.Compare(first, second),
		)
	})
	rows := make([]serverRow, len(names))
	for position, name := range names {
		summary := session.Summarize(members[name])
		rows[position] = serverRow{
			Name:    session.Printable(name),
			Address: session.Printable(addresses[name]),
			State:   string(summary.State),
			Count:   len(members[name]),
		}
	}
	return rows
}

// compareBool orders false before true.
func compareBool(first, second bool) int {
	switch {
	case first == second:
		return 0
	case second:
		return -1
	default:
		return 1
	}
}

// unavailableMessage says in a few words why the sessions cannot be read.
func unavailableMessage(err error) string {
	var mismatch *daemon.VersionMismatchError
	switch {
	case errors.Is(err, daemon.ErrNotRunning), errors.Is(err, daemon.ErrConnectionLost):
		return "Mutagen daemon not running"
	case errors.As(err, &mismatch):
		return fmt.Sprintf("Mutagen %s daemon, needs %s", mismatch.Daemon, mismatch.Built)
	default:
		firstLine, _, _ := strings.Cut(err.Error(), "\n")
		return firstLine
	}
}

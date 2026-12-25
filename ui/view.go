package main

import (
	"cmp"
	"errors"
	"fmt"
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
	ID      string `json:"id"`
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
	// Servers are the IDs of the sync's servers.
	Servers  []string     `json:"servers"`
	Sessions []sessionRow `json:"sessions"`
}

type sessionRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail"`
	Alpha  place  `json:"alpha"`
	Beta   place  `json:"beta"`
	OneWay bool   `json:"oneWay"`
}

// place is one side of a session.
type place struct {
	// ServerID and Server are the ID and the name of the server.
	ServerID string `json:"serverId"`
	Server   string `json:"server"`
	Path     string `json:"path"`
	// Local means the place is on this computer.
	Local bool `json:"local"`
}

// viewer turns follower updates into views.
type viewer struct {
	// locate finds the servers of endpoints.
	locate func([]session.Endpoint) func(session.Endpoint) server.Server
	// server is what locate has answered for the update at hand. All parts of
	// a view use it, so that they fit together.
	server func(session.Endpoint) server.Server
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
		// There are no servers to find names for.
		v.locate(nil)
		result.State = stateUnavailable
		result.Message = session.Printable(unavailableMessage(update.Err))
		result.tooltip = "Mutascope: " + result.Message
		return result
	}

	var endpoints []session.Endpoint
	for _, item := range update.Sessions {
		endpoints = append(endpoints, item.Alpha, item.Beta)
	}
	v.server = v.locate(endpoints)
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

	result.Servers = v.serverRows(syncs)
	names := map[string]string{}
	for _, row := range result.Servers {
		names[row.ID] = row.Name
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
			if id := session.Printable(found.ID); !slices.Contains(row.Servers, id) {
				row.Servers = append(row.Servers, id)
			}
		}
		for _, item := range sync.Sessions {
			row.Sessions = append(row.Sessions, sessionRow{
				ID:     item.Identifier,
				Name:   session.Printable(item.Label()),
				State:  string(item.State()),
				Detail: session.Printable(item.Detail()),
				Alpha:  v.place(item.Alpha, names),
				Beta:   v.place(item.Beta, names),
				OneWay: item.Mode.OneWay(),
			})
		}
		result.Syncs = append(result.Syncs, row)
	}
	return result
}

// servers are the servers that a sync's sessions synchronize with, once for
// each address: a server can have several users. A sync between folders of this
// computer has server.ThisComputer.
func (v viewer) servers(sync session.Sync) []server.Server {
	var servers []server.Server
	for _, item := range sync.Sessions {
		for _, endpoint := range []session.Endpoint{item.Alpha, item.Beta} {
			found := v.server(endpoint)
			if found != server.ThisComputer && !slices.Contains(servers, found) {
				servers = append(servers, found)
			}
		}
	}
	if servers == nil {
		return []server.Server{server.ThisComputer}
	}
	return servers
}

// place describes an endpoint. names are what the view calls the servers, by
// ID.
func (v viewer) place(endpoint session.Endpoint, names map[string]string) place {
	found := v.server(endpoint)
	path, local := endpoint.Path, found == server.ThisComputer
	if local {
		path = shorten(path, v.home)
	}
	id := session.Printable(found.ID)
	return place{
		ServerID: id,
		// This computer has no row if it only has the other side of syncs.
		Server: cmp.Or(names[id], session.Printable(found.Name)),
		Path:   session.Printable(path),
		Local:  local,
	}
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
func (v viewer) serverRows(syncs []session.Sync) []serverRow {
	type entry struct {
		server    server.Server
		addresses []string
		syncs     []session.Sync
	}
	entries := map[string]*entry{}
	sameName := map[string]int{}
	for _, sync := range syncs {
		for _, found := range v.servers(sync) {
			known := entries[found.ID]
			if known == nil {
				known = &entry{server: found}
				entries[found.ID] = known
				sameName[found.Name]++
			}
			if len(known.syncs) == 0 || known.syncs[len(known.syncs)-1].ID != sync.ID {
				known.syncs = append(known.syncs, sync)
			}
			// One for each user.
			if found.Address != "" && !slices.Contains(known.addresses, found.Address) {
				known.addresses = append(known.addresses, found.Address)
			}
		}
	}

	rows := []serverRow{}
	for _, known := range entries {
		slices.Sort(known.addresses)
		address := strings.Join(known.addresses, ", ")
		name := known.server.Name
		// For example a container and an SSH host.
		if sameName[name] > 1 {
			name = fmt.Sprintf("%s (%s)", name, address)
		}
		rows = append(rows, serverRow{
			ID:      session.Printable(known.server.ID),
			Name:    session.Printable(name),
			Address: session.Printable(address),
			State:   string(session.Summarize(known.syncs).State),
			Count:   len(known.syncs),
		})
	}
	slices.SortFunc(rows, func(first, second serverRow) int {
		return cmp.Or(
			compareBool(first.ID == server.ThisComputer.ID, second.ID == server.ThisComputer.ID),
			cmp.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name)),
			cmp.Compare(first.ID, second.ID),
		)
	})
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

package session

// SyncLabel is the Mutagen label that says which sync a session belongs to.
// Its value is the name of the sync. Mutagen keeps it with the session, so
// Mutascope needs no list of its own.
const SyncLabel = "mutascope.sync"

// Sync is what a user sets up: one or more sessions that belong together, for
// example a folder, and a subfolder of it that goes in one direction only.
type Sync struct {
	// ID identifies the sync among all syncs.
	ID string
	// Name is what to call the sync.
	Name string
	// Sessions are the sessions of the sync, worst first. There is at least
	// one.
	Sessions []Session
}

// GroupSyncs groups sessions into syncs, worst first. A session without
// SyncLabel is a sync of its own.
func GroupSyncs(sessions []Session) []Sync {
	var syncs []Sync
	positions := map[string]int{}
	for _, item := range sessions {
		// The prefixes keep a label apart from a session with the same
		// identifier.
		name := item.Labels[SyncLabel]
		id := "label:" + name
		if name == "" {
			id, name = "session:"+item.Identifier, item.Label()
		}
		position, known := positions[id]
		if !known {
			position = len(syncs)
			positions[id] = position
			syncs = append(syncs, Sync{ID: id, Name: name})
		}
		syncs[position].Sessions = append(syncs[position].Sessions, item)
	}
	for position := range syncs {
		syncs[position].Sessions = SortByState(syncs[position].Sessions)
	}
	return SortByState(syncs)
}

// State is the worst state of the sync's sessions that are not paused, or
// StatePaused if all are.
func (s Sync) State() State {
	if state := Summarize(s.Sessions).State; state != StateNone {
		return state
	}
	return StatePaused
}

// Detail is the detail of the worst session. With several sessions, it starts
// with the name of that session.
func (s Sync) Detail() string {
	worst := s.Sessions[0]
	detail := worst.Detail()
	if detail == "" || len(s.Sessions) == 1 {
		return detail
	}
	return worst.Label() + ": " + detail
}

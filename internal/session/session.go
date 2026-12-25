// Package session is Mutascope's own model of a Mutagen synchronization
// session. Front ends depend on this model, never on Mutagen's types, so the
// way session data is obtained can change without touching them.
package session

import (
	"encoding/json"
	"time"
)

// Status is the status Mutagen reports for a session, in Mutagen's own
// spelling.
type Status string

// The statuses of Mutagen 0.18.
const (
	StatusDisconnected           Status = "disconnected"
	StatusHaltedOnRootEmptied    Status = "halted-on-root-emptied"
	StatusHaltedOnRootDeletion   Status = "halted-on-root-deletion"
	StatusHaltedOnRootTypeChange Status = "halted-on-root-type-change"
	StatusConnectingAlpha        Status = "connecting-alpha"
	StatusConnectingBeta         Status = "connecting-beta"
	StatusWatching               Status = "watching"
	StatusScanning               Status = "scanning"
	StatusWaitingForRescan       Status = "waiting-for-rescan"
	StatusReconciling            Status = "reconciling"
	StatusStagingAlpha           Status = "staging-alpha"
	StatusStagingBeta            Status = "staging-beta"
	StatusTransitioning          Status = "transitioning"
	StatusSaving                 Status = "saving"
)

// State is the one-word condition of a session, as defined in spec/04-cli.md.
type State string

// The session states.
const (
	StatePaused     State = "paused"
	StateProblem    State = "problem"
	StateConnecting State = "connecting"
	StateIdle       State = "idle"
	StateSyncing    State = "syncing"
	// StateNone is the summary of no sessions, or of paused ones only. No
	// session is in it.
	StateNone State = "none"
)

// Protocol is how Mutagen reaches an endpoint, in Mutagen's own spelling.
type Protocol string

// The protocols of Mutagen 0.18.
const (
	ProtocolLocal  Protocol = "local"
	ProtocolSSH    Protocol = "ssh"
	ProtocolDocker Protocol = "docker"
)

// Mode is how a session treats changes, in Mutagen's own spelling.
type Mode string

// The modes of Mutagen 0.18.
const (
	ModeTwoWaySafe     Mode = "two-way-safe"
	ModeTwoWayResolved Mode = "two-way-resolved"
	ModeOneWaySafe     Mode = "one-way-safe"
	ModeOneWayReplica  Mode = "one-way-replica"
)

// OneWay reports whether changes go from alpha to beta only.
func (m Mode) OneWay() bool {
	return m == ModeOneWaySafe || m == ModeOneWayReplica
}

// Staging is the progress of files being transferred to an endpoint.
type Staging struct {
	Path          string `json:"path"`
	ReceivedFiles uint64 `json:"receivedFiles"`
	ExpectedFiles uint64 `json:"expectedFiles"`
	ReceivedSize  uint64 `json:"receivedSize"`
}

// Endpoint is one side of a session.
type Endpoint struct {
	URL string `json:"url"`
	// Protocol, User, Host, Port and Path are the parts of URL. Only Protocol
	// and Path are set for a folder on this computer. Host is a container for
	// ProtocolDocker. Port is zero if the URL has none.
	Protocol Protocol `json:"protocol"`
	User     string   `json:"user,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     uint32   `json:"port,omitempty"`
	Path     string   `json:"path"`
	// Docker is the Docker daemon of a container: its context or its host. It
	// is empty for the default one.
	Docker             string `json:"docker,omitempty"`
	Connected          bool   `json:"connected"`
	Scanned            bool   `json:"scanned"`
	Directories        uint64 `json:"directories"`
	Files              uint64 `json:"files"`
	SymbolicLinks      uint64 `json:"symbolicLinks"`
	TotalFileSize      uint64 `json:"totalFileSize"`
	ScanProblems       uint64 `json:"scanProblems"`
	TransitionProblems uint64 `json:"transitionProblems"`
	// NamedProblems are the first scan and transition problems. The daemon
	// names at most ten of each and counts the rest.
	NamedProblems []Problem `json:"namedProblems,omitempty"`
	Staging       *Staging  `json:"staging,omitempty"`
}

// Problem is something that kept Mutagen from reading or writing a path.
type Problem struct {
	// Path is relative to the endpoint, and empty for the endpoint itself.
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Conflict is a path that Mutagen does not synchronize, because it changed in
// both places.
type Conflict struct {
	// Path is relative to the endpoints, and empty for the endpoints
	// themselves.
	Path string `json:"path"`
	// Alpha and Beta are what happened in each place, at Path or below it.
	Alpha []Change `json:"alpha"`
	Beta  []Change `json:"beta"`
}

// Change is what happened to a path since the last synchronization.
type Change struct {
	Path string     `json:"path"`
	Kind ChangeKind `json:"kind"`
}

// ChangeKind says what happened to a path, in a word.
type ChangeKind string

// The kinds of changes. Some only say what there is, because Mutagen also
// reports a side that did not change.
const (
	ChangeCreated   ChangeKind = "created"
	ChangeChanged   ChangeKind = "changed"
	ChangeDeleted   ChangeKind = "deleted"
	ChangeUnchanged ChangeKind = "unchanged"
	ChangeAbsent    ChangeKind = "absent"
	// ChangeUnsynced is for something that Mutagen does not synchronize, such
	// as an ignored file. When it got there is not known.
	ChangeUnsynced ChangeKind = "unsynced"
	// ChangeUnreadable is for something that Mutagen cannot read.
	ChangeUnreadable ChangeKind = "unreadable"
	// ChangeUnknown is for a folder. Mutagen does not report whether something
	// in it has changed.
	ChangeUnknown ChangeKind = "unknown"
)

// Session is one synchronization session and its current condition.
type Session struct {
	Identifier string            `json:"identifier"`
	Name       string            `json:"name,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Alpha      Endpoint          `json:"alpha"`
	Beta       Endpoint          `json:"beta"`
	Mode       Mode              `json:"mode"`
	Paused     bool              `json:"paused"`
	// Manual means the session synchronizes only when it is flushed: both
	// endpoints are in Mutagen's no-watch mode.
	Manual           bool   `json:"manual"`
	Status           Status `json:"status"`
	LastError        string `json:"lastError,omitempty"`
	SuccessfulCycles uint64 `json:"successfulCycles"`
	Conflicts        uint64 `json:"conflicts"`
	// NamedConflicts are the first conflicts. The daemon names at most ten
	// and counts the rest.
	NamedConflicts []Conflict `json:"namedConflicts,omitempty"`
	// Ignores are the ignore rules, in Mutagen's syntax. The last rule that
	// matches a path wins.
	Ignores []string `json:"ignores,omitempty"`
	// IgnoreSyntax is how to read the rules: "mutagen" or "docker".
	IgnoreSyntax string `json:"ignoreSyntax"`
	// IgnoreVCS means that folders such as .git are ignored, whatever the
	// rules say.
	IgnoreVCS bool      `json:"ignoreVCS"`
	Created   time.Time `json:"created"`
}

// Problems is the number of scan and transition problems on both endpoints.
func (s Session) Problems() uint64 {
	return s.Alpha.ScanProblems + s.Alpha.TransitionProblems +
		s.Beta.ScanProblems + s.Beta.TransitionProblems
}

// State reduces the session to one state. The order of the checks is the order
// of the table in spec/04-cli.md.
func (s Session) State() State {
	if s.Paused {
		return StatePaused
	}
	// Mutagen reconnects after every failed synchronization and keeps the
	// error meanwhile, so an error counts here while connecting too. When a
	// large session fails every time, that can be the only moment it shows.
	if s.halted() || s.LastError != "" || s.Conflicts > 0 || s.Problems() > 0 {
		return StateProblem
	}
	switch s.Status {
	case StatusDisconnected, StatusConnectingAlpha, StatusConnectingBeta:
		return StateConnecting
	case StatusWatching:
		return StateIdle
	}
	return StateSyncing
}

// connecting reports whether Mutagen is connecting to an endpoint.
func (s Session) connecting() bool {
	return s.Status == StatusConnectingAlpha || s.Status == StatusConnectingBeta
}

func (s Session) halted() bool {
	switch s.Status {
	case StatusHaltedOnRootEmptied, StatusHaltedOnRootDeletion, StatusHaltedOnRootTypeChange:
		return true
	}
	return false
}

// MarshalJSON adds the derived state to the session's fields.
func (s Session) MarshalJSON() ([]byte, error) {
	type fields Session
	return json.Marshal(struct {
		fields
		State State `json:"state"`
	}{fields(s), s.State()})
}

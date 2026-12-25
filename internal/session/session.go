// Package session is Mutascope's own model of a Mutagen synchronization
// session. Front ends depend on this model, never on Mutagen's types, so the
// way session data is obtained can change without touching them.
package session

import "encoding/json"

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
)

// Staging is the progress of files being transferred to an endpoint.
type Staging struct {
	Path          string `json:"path"`
	ReceivedFiles uint64 `json:"receivedFiles"`
	ExpectedFiles uint64 `json:"expectedFiles"`
	ReceivedSize  uint64 `json:"receivedSize"`
}

// Endpoint is one side of a session.
type Endpoint struct {
	URL                string   `json:"url"`
	Connected          bool     `json:"connected"`
	Scanned            bool     `json:"scanned"`
	Directories        uint64   `json:"directories"`
	Files              uint64   `json:"files"`
	SymbolicLinks      uint64   `json:"symbolicLinks"`
	TotalFileSize      uint64   `json:"totalFileSize"`
	ScanProblems       uint64   `json:"scanProblems"`
	TransitionProblems uint64   `json:"transitionProblems"`
	Staging            *Staging `json:"staging,omitempty"`
}

// Session is one synchronization session and its current condition.
type Session struct {
	Identifier       string            `json:"identifier"`
	Name             string            `json:"name,omitempty"`
	Labels           map[string]string `json:"labels,omitempty"`
	Alpha            Endpoint          `json:"alpha"`
	Beta             Endpoint          `json:"beta"`
	Paused           bool              `json:"paused"`
	Status           Status            `json:"status"`
	LastError        string            `json:"lastError,omitempty"`
	SuccessfulCycles uint64            `json:"successfulCycles"`
	Conflicts        uint64            `json:"conflicts"`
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
	if s.halted() || s.Conflicts > 0 || s.Problems() > 0 {
		return StateProblem
	}
	// Mutagen keeps the error of a failed synchronization while it
	// reconnects. The session is connecting, and Detail shows the error.
	if s.Status == StatusConnectingAlpha || s.Status == StatusConnectingBeta {
		return StateConnecting
	}
	// Disconnected with an error, Mutagen waits to try again after a failed
	// synchronization. A synchronization that keeps failing spends almost
	// all its time here; a lost connection spends it connecting.
	if s.LastError != "" {
		return StateProblem
	}
	switch s.Status {
	case StatusDisconnected:
		return StateConnecting
	case StatusWatching:
		return StateIdle
	}
	return StateSyncing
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

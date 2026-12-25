package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/session"
)

// stateUnavailable is the view's state when the sessions cannot be read. The
// other states are the session states.
const stateUnavailable = "unavailable"

// view is everything the front end draws. Its JSON form is the contract with
// frontend/app.js.
//
// Names, paths and messages come from outside Mutascope. They are stored here
// already escaped with session.Printable, so that no text can, for example,
// show a file name back to front.
type view struct {
	// State is the summary state, which is "none" without sessions that are
	// not paused, or stateUnavailable.
	State string `json:"state"`
	// Message says why the state is unavailable. It is empty otherwise.
	Message string `json:"message"`
	// Counts are the session counts per state, worst first, without zeros.
	Counts   []stateCount `json:"counts"`
	Sessions []sessionRow `json:"sessions"`

	// tooltip is the text for the tray icon. The front end does not get it.
	tooltip string
}

type stateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type sessionRow struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Alpha  string `json:"alpha"`
	Beta   string `json:"beta"`
	Detail string `json:"detail"`
}

// newView turns a follower update into a view.
func newView(update daemon.Update) view {
	if update.Err != nil {
		message := session.Printable(unavailableMessage(update.Err))
		return view{
			State:    stateUnavailable,
			Message:  message,
			Counts:   []stateCount{},
			Sessions: []sessionRow{},
			tooltip:  "Mutascope: " + message,
		}
	}

	report := session.NewReport(update.Sessions)
	result := view{
		State:    string(report.Summary.State),
		Counts:   []stateCount{},
		Sessions: make([]sessionRow, len(report.Sessions)),
		tooltip:  "Mutascope: " + report.Summary.String(),
	}
	for _, group := range []stateCount{
		{string(session.StateProblem), report.Summary.Problem},
		{string(session.StateConnecting), report.Summary.Connecting},
		{string(session.StateSyncing), report.Summary.Syncing},
		{string(session.StateIdle), report.Summary.Idle},
		{string(session.StatePaused), report.Summary.Paused},
	} {
		if group.Count > 0 {
			result.Counts = append(result.Counts, group)
		}
	}
	for index, item := range report.Sessions {
		result.Sessions[index] = sessionRow{
			Name:   session.Printable(item.Label()),
			State:  string(item.State()),
			Alpha:  session.Printable(item.Alpha.URL),
			Beta:   session.Printable(item.Beta.URL),
			Detail: session.Printable(item.Detail()),
		}
	}
	return result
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

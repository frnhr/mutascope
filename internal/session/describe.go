package session

import (
	"fmt"
	"strings"
)

// Label is the session's name, or its identifier if it has no name.
func (s Session) Label() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Identifier
}

// Detail says why the session is in its state, in a few words. It is empty
// for a session that needs no explanation.
func (s Session) Detail() string {
	switch s.State() {
	case StateProblem:
		return s.problemDetail()
	case StateConnecting:
		return string(s.Status)
	case StateSyncing:
		return s.syncingDetail()
	case StateIdle:
		if s.Manual {
			return "manual sync"
		}
		return ""
	default:
		return ""
	}
}

// Activity is what Mutagen is doing with the session, or why it has stopped.
// It is empty for a session that only waits for changes. Unlike Detail, it
// leaves out errors, conflicts and problems.
func (s Session) Activity() string {
	switch {
	case s.Paused:
		return ""
	case s.halted() || s.connecting() || s.Status == StatusDisconnected:
		return string(s.Status)
	case s.Status != StatusWatching:
		return s.syncingDetail()
	case s.Manual:
		return "manual sync"
	default:
		return ""
	}
}

func (s Session) problemDetail() string {
	var parts []string
	if s.halted() || s.connecting() {
		parts = append(parts, string(s.Status))
	}
	if s.LastError != "" {
		firstLine, _, _ := strings.Cut(s.LastError, "\n")
		if s.connecting() {
			firstLine = "last error: " + firstLine
		}
		parts = append(parts, firstLine)
	}
	if s.Conflicts > 0 {
		parts = append(parts, count(s.Conflicts, "conflict"))
	}
	if problems := s.Problems(); problems > 0 {
		parts = append(parts, count(problems, "problem"))
	}
	return strings.Join(parts, "; ")
}

func (s Session) syncingDetail() string {
	var staging *Staging
	switch s.Status {
	case StatusStagingAlpha:
		staging = s.Alpha.Staging
	case StatusStagingBeta:
		staging = s.Beta.Staging
	}
	if staging == nil {
		return string(s.Status)
	}
	return fmt.Sprintf("%s %d/%d files", s.Status, staging.ReceivedFiles, staging.ExpectedFiles)
}

// String reads like "problem: 1 problem, 2 syncing, 8 idle". States without
// sessions are left out.
func (s Summary) String() string {
	var parts []string
	for _, group := range []struct {
		count int
		state State
	}{
		{s.Problem, StateProblem},
		{s.Connecting, StateConnecting},
		{s.Syncing, StateSyncing},
		{s.Idle, StateIdle},
		{s.Paused, StatePaused},
	} {
		if group.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", group.count, group.state))
		}
	}
	if len(parts) == 0 {
		return string(s.State)
	}
	return fmt.Sprintf("%s: %s", s.State, strings.Join(parts, ", "))
}

// count formats a number with a noun, adding "s" unless the number is 1.
func count(number uint64, noun string) string {
	if number == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", number, noun)
}

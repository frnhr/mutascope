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
		if s.LastError != "" {
			return fmt.Sprintf("%s; last error: %s", s.Status, firstLine(s.LastError))
		}
		return string(s.Status)
	case StateSyncing:
		return s.syncingDetail()
	default:
		return ""
	}
}

func (s Session) problemDetail() string {
	var parts []string
	if s.halted() {
		parts = append(parts, string(s.Status))
	}
	if s.LastError != "" {
		parts = append(parts, firstLine(s.LastError))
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

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// count formats a number with a noun, adding "s" unless the number is 1.
func count(number uint64, noun string) string {
	if number == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", number, noun)
}

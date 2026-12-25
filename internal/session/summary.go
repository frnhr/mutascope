package session

import "slices"

// Summary reduces a set of sessions to one state and a count per state.
type Summary struct {
	State      State `json:"state"`
	Problem    int   `json:"problem"`
	Connecting int   `json:"connecting"`
	Syncing    int   `json:"syncing"`
	Idle       int   `json:"idle"`
	Paused     int   `json:"paused"`
}

// Summarize computes the summary of sessions. Paused sessions are counted but
// do not affect the summary state. Without sessions that are not paused, the
// state is StateNone.
func Summarize(sessions []Session) Summary {
	summary := Summary{State: StateNone}
	for _, session := range sessions {
		switch session.State() {
		case StateProblem:
			summary.Problem++
		case StateConnecting:
			summary.Connecting++
		case StateSyncing:
			summary.Syncing++
		case StateIdle:
			summary.Idle++
		case StatePaused:
			summary.Paused++
		}
	}
	switch {
	case summary.Problem > 0:
		summary.State = StateProblem
	case summary.Connecting > 0:
		summary.State = StateConnecting
	case summary.Syncing > 0:
		summary.State = StateSyncing
	case summary.Idle > 0:
		summary.State = StateIdle
	}
	return summary
}

// stateRank orders states from the one that most needs attention to the one
// that needs none.
func stateRank(state State) int {
	switch state {
	case StateProblem:
		return 0
	case StateConnecting:
		return 1
	case StateSyncing:
		return 2
	case StateIdle:
		return 3
	default:
		return 4
	}
}

// SortByState returns a copy of sessions ordered by state, worst first.
// Sessions in the same state keep their order.
func SortByState(sessions []Session) []Session {
	sorted := slices.Clone(sessions)
	if sorted == nil {
		sorted = []Session{}
	}
	slices.SortStableFunc(sorted, func(first, second Session) int {
		return stateRank(first.State()) - stateRank(second.State())
	})
	return sorted
}

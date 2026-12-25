package session

import "slices"

// stateful is a Session or a Sync.
type stateful interface {
	State() State
}

// Summary reduces a set of sessions or syncs to one state and a count per
// state.
type Summary struct {
	State      State `json:"state"`
	Problem    int   `json:"problem"`
	Connecting int   `json:"connecting"`
	Syncing    int   `json:"syncing"`
	Idle       int   `json:"idle"`
	Paused     int   `json:"paused"`
}

// Summarize computes the summary of sessions or syncs. Paused ones are counted
// but do not affect the summary state. Without any that are not paused, the
// state is StateNone.
func Summarize[Item stateful](items []Item) Summary {
	summary := Summary{State: StateNone}
	for _, item := range items {
		switch item.State() {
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

// SortByState returns a copy of items ordered by state, worst first. Items in
// the same state keep their order.
func SortByState[Item stateful](items []Item) []Item {
	sorted := slices.Clone(items)
	if sorted == nil {
		sorted = []Item{}
	}
	slices.SortStableFunc(sorted, func(first, second Item) int {
		return stateRank(first.State()) - stateRank(second.State())
	})
	return sorted
}

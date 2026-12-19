package session

// Summary reduces a set of sessions to one state and a count per state.
type Summary struct {
	State   State `json:"state"`
	Problem int   `json:"problem"`
	Syncing int   `json:"syncing"`
	Idle    int   `json:"idle"`
	Paused  int   `json:"paused"`
}

// Summarize computes the summary of sessions. Paused sessions are counted but
// do not affect the summary state.
func Summarize(sessions []Session) Summary {
	summary := Summary{State: StateIdle}
	for _, session := range sessions {
		switch session.State() {
		case StateProblem:
			summary.Problem++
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
	case summary.Syncing > 0:
		summary.State = StateSyncing
	}
	return summary
}

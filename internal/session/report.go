package session

// Report is what every front end shows: the sessions, worst first, and their
// summary. It is also the JSON form of the status output.
type Report struct {
	Summary  Summary   `json:"summary"`
	Sessions []Session `json:"sessions"`
}

// NewReport builds the report of sessions. It does not change its argument.
func NewReport(sessions []Session) Report {
	return Report{
		Summary:  Summarize(sessions),
		Sessions: SortByState(sessions),
	}
}

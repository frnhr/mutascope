package session

import "testing"

func TestNewReport(t *testing.T) {
	sessions := []Session{
		{Name: "idle", Status: StatusWatching},
		{Name: "problem", Status: StatusWatching, Conflicts: 1},
	}
	report := NewReport(sessions)

	if want := (Summary{State: StateProblem, Problem: 1, Idle: 1}); report.Summary != want {
		t.Errorf("Summary = %+v, want %+v", report.Summary, want)
	}
	if len(report.Sessions) != 2 || report.Sessions[0].Name != "problem" {
		t.Errorf("Sessions = %+v, want the problem session first", report.Sessions)
	}
	if sessions[0].Name != "idle" {
		t.Error("NewReport changed its argument")
	}
	if empty := NewReport(nil); empty.Sessions == nil {
		t.Error("NewReport(nil).Sessions is nil, want an empty list for JSON")
	}
}

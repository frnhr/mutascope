package session

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestState(t *testing.T) {
	cases := []struct {
		name    string
		session Session
		want    State
	}{
		{"watching", Session{Status: StatusWatching}, StateIdle},
		{"scanning", Session{Status: StatusScanning}, StateSyncing},
		{"staging", Session{Status: StatusStagingBeta}, StateSyncing},
		{"connecting", Session{Status: StatusConnectingBeta}, StateConnecting},
		{"disconnected before first connect", Session{Status: StatusDisconnected}, StateConnecting},
		{"reconnecting after a failure", Session{Status: StatusConnectingAlpha, LastError: "connection lost"}, StateConnecting},
		{"waiting to try again after a failure", Session{Status: StatusDisconnected, LastError: "staging would exceed allowed entry count"}, StateProblem},
		{"conflicts while connecting", Session{Status: StatusConnectingBeta, Conflicts: 1}, StateProblem},
		{"unknown status", Session{Status: "something-new"}, StateSyncing},
		{"halted", Session{Status: StatusHaltedOnRootDeletion}, StateProblem},
		{"scan error", Session{Status: StatusWaitingForRescan, LastError: "alpha scan error"}, StateProblem},
		{"conflicts while watching", Session{Status: StatusWatching, Conflicts: 1}, StateProblem},
		{"scan problem", Session{Status: StatusWatching, Alpha: Endpoint{ScanProblems: 1}}, StateProblem},
		{"transition problem", Session{Status: StatusWatching, Beta: Endpoint{TransitionProblems: 1}}, StateProblem},
		{"paused", Session{Paused: true, Status: StatusDisconnected}, StatePaused},
		{"paused wins over problem", Session{Paused: true, LastError: "failed", Conflicts: 2}, StatePaused},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.session.State(); got != testCase.want {
				t.Errorf("State() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	idle := Session{Status: StatusWatching}
	syncing := Session{Status: StatusScanning}
	connecting := Session{Status: StatusConnectingBeta}
	problem := Session{Status: StatusWatching, Conflicts: 1}
	paused := Session{Paused: true}

	cases := []struct {
		name     string
		sessions []Session
		want     Summary
	}{
		{"no sessions", nil, Summary{State: StateIdle}},
		{"all idle", []Session{idle, idle}, Summary{State: StateIdle, Idle: 2}},
		{"syncing beats idle", []Session{idle, syncing}, Summary{State: StateSyncing, Idle: 1, Syncing: 1}},
		{"connecting beats syncing", []Session{syncing, connecting}, Summary{State: StateConnecting, Connecting: 1, Syncing: 1}},
		{"problem beats all", []Session{syncing, problem, idle, connecting}, Summary{State: StateProblem, Problem: 1, Connecting: 1, Syncing: 1, Idle: 1}},
		{"paused does not count", []Session{paused, idle}, Summary{State: StateIdle, Idle: 1, Paused: 1}},
		{"only paused", []Session{paused}, Summary{State: StateIdle, Paused: 1}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := Summarize(testCase.sessions); got != testCase.want {
				t.Errorf("Summarize() = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestSessionJSONIncludesState(t *testing.T) {
	encoded, err := json.Marshal(Session{Identifier: "sync_1", Status: StatusWatching, Conflicts: 2})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["state"] != "problem" {
		t.Errorf("state = %v, want %q", decoded["state"], "problem")
	}
	if decoded["identifier"] != "sync_1" {
		t.Errorf("identifier = %v, want %q", decoded["identifier"], "sync_1")
	}
}

func TestSortByState(t *testing.T) {
	sessions := []Session{
		{Name: "paused", Paused: true},
		{Name: "idle-1", Status: StatusWatching},
		{Name: "problem", Status: StatusWatching, Conflicts: 1},
		{Name: "idle-2", Status: StatusWatching},
		{Name: "syncing", Status: StatusScanning},
		{Name: "connecting", Status: StatusConnectingBeta},
	}
	sorted := SortByState(sessions)

	var names []string
	for _, session := range sorted {
		names = append(names, session.Name)
	}
	want := []string{"problem", "connecting", "syncing", "idle-1", "idle-2", "paused"}
	if !slices.Equal(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
	if sessions[0].Name != "paused" {
		t.Error("SortByState changed its argument")
	}
	if empty := SortByState(nil); empty == nil || len(empty) != 0 {
		t.Errorf("SortByState(nil) = %#v, want an empty, non-nil slice", empty)
	}
}

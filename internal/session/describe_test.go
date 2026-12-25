package session

import "testing"

func TestLabel(t *testing.T) {
	if got := (Session{Identifier: "sync_1", Name: "web"}).Label(); got != "web" {
		t.Errorf("Label() = %q, want the name", got)
	}
	if got := (Session{Identifier: "sync_1"}).Label(); got != "sync_1" {
		t.Errorf("Label() = %q, want the identifier of an unnamed session", got)
	}
}

func TestDetail(t *testing.T) {
	cases := []struct {
		name    string
		session Session
		want    string
	}{
		{"idle", Session{Status: StatusWatching}, ""},
		{"idle, synchronized only when flushed", Session{Status: StatusWatching, Manual: true}, "manual sync"},
		{"syncing a flush", Session{Status: StatusScanning, Manual: true}, "scanning"},
		{"paused, whatever else", Session{Paused: true, LastError: "failed", Conflicts: 1}, ""},
		{"connecting", Session{Status: StatusConnectingBeta}, "connecting-beta"},
		{"scanning", Session{Status: StatusScanning}, "scanning"},
		{
			"staging with progress",
			Session{Status: StatusStagingBeta, Beta: Endpoint{Staging: &Staging{ReceivedFiles: 7, ExpectedFiles: 20}}},
			"staging-beta 7/20 files",
		},
		{"staging before progress is known", Session{Status: StatusStagingAlpha}, "staging-alpha"},
		{
			"reconnecting after a failure, first line of the error only",
			Session{Status: StatusConnectingBeta, LastError: "unable to connect to beta\nssh: timed out"},
			"connecting-beta; last error: unable to connect to beta",
		},
		{
			"last error, first line only",
			Session{Status: StatusDisconnected, LastError: "unable to connect to beta\nssh: timed out"},
			"unable to connect to beta",
		},
		{"halted", Session{Status: StatusHaltedOnRootDeletion}, "halted-on-root-deletion"},
		{
			"several conflicts and one problem",
			Session{Status: StatusWatching, Conflicts: 3, Beta: Endpoint{TransitionProblems: 1}},
			"3 conflicts; 1 problem",
		},
		{
			"one conflict and several problems",
			Session{Status: StatusWatching, Conflicts: 1, Alpha: Endpoint{ScanProblems: 2}},
			"1 conflict; 2 problems",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.session.Detail(); got != testCase.want {
				t.Errorf("Detail() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestActivity(t *testing.T) {
	cases := []struct {
		name    string
		session Session
		want    string
	}{
		{"waiting for changes", Session{Status: StatusWatching}, ""},
		{"conflicts are not an activity", Session{Status: StatusWatching, Conflicts: 1}, ""},
		{"synchronized only when flushed", Session{Status: StatusWatching, Manual: true}, "manual sync"},
		{"halted, without any error", Session{Status: StatusHaltedOnRootDeletion}, "halted-on-root-deletion"},
		{"reconnecting after an error", Session{Status: StatusConnectingBeta, LastError: "failed"}, "connecting-beta"},
		{"waiting to try again", Session{Status: StatusDisconnected, LastError: "failed"}, "disconnected"},
		{"staging despite conflicts", Session{Status: StatusStagingBeta, Conflicts: 1, Beta: Endpoint{Staging: &Staging{ReceivedFiles: 7, ExpectedFiles: 20}}}, "staging-beta 7/20 files"},
		{"paused", Session{Paused: true, Status: StatusDisconnected}, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.session.Activity(); got != testCase.want {
				t.Errorf("Activity() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestSummaryString(t *testing.T) {
	cases := []struct {
		summary Summary
		want    string
	}{
		{Summary{State: StateNone}, "none"},
		{Summary{State: StateIdle, Idle: 11}, "idle: 11 idle"},
		{Summary{State: StateIdle, Idle: 1, Paused: 2}, "idle: 1 idle, 2 paused"},
		{Summary{State: StateNone, Paused: 2}, "none: 2 paused"},
		{
			Summary{State: StateProblem, Problem: 1, Connecting: 1, Syncing: 2, Idle: 8},
			"problem: 1 problem, 1 connecting, 2 syncing, 8 idle",
		},
	}
	for _, testCase := range cases {
		if got := testCase.summary.String(); got != testCase.want {
			t.Errorf("%+v: String() = %q, want %q", testCase.summary, got, testCase.want)
		}
	}
}

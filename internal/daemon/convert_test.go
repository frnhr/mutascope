package daemon

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/mutagen-io/mutagen/pkg/identifier"
	"github.com/mutagen-io/mutagen/pkg/selection"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization/compression"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core"
	"github.com/mutagen-io/mutagen/pkg/synchronization/core/ignore"
	"github.com/mutagen-io/mutagen/pkg/synchronization/rsync"
	"github.com/mutagen-io/mutagen/pkg/url"

	"github.com/frnhr/mutascope/internal/session"
)

// localPath is an absolute path on the system the tests run on. Mutagen
// rejects a local URL whose path is not absolute there.
func localPath() string {
	if runtime.GOOS == "windows" {
		return `C:\projects\web`
	}
	return "/projects/web"
}

// validState returns a session state that passes Mutagen's validation: a
// local folder synchronized to an SSH host, watching for changes.
func validState(t *testing.T) *synchronization.State {
	t.Helper()
	sessionIdentifier, err := identifier.New(identifier.PrefixSynchronization)
	if err != nil {
		t.Fatal(err)
	}
	return &synchronization.State{
		Session: &synchronization.Session{
			Identifier:   sessionIdentifier,
			Version:      synchronization.DefaultVersion,
			CreationTime: timestamppb.Now(),
			Alpha: &url.URL{
				Kind:     url.Kind_Synchronization,
				Protocol: url.Protocol_Local,
				Path:     localPath(),
			},
			Beta: &url.URL{
				Kind:     url.Kind_Synchronization,
				Protocol: url.Protocol_SSH,
				User:     "dev",
				Host:     "example.com",
				Path:     "/srv/web",
			},
			Configuration:      &synchronization.Configuration{},
			ConfigurationAlpha: &synchronization.Configuration{},
			ConfigurationBeta:  &synchronization.Configuration{},
			Name:               "web",
			Labels:             map[string]string{"host": "example"},
		},
		Status:     synchronization.Status_Watching,
		AlphaState: &synchronization.EndpointState{},
		BetaState:  &synchronization.EndpointState{},
	}
}

func TestValidStateIsValid(t *testing.T) {
	state := validState(t)
	if err := state.EnsureValid(); err != nil {
		t.Fatalf("the test fixture is not a valid Mutagen state: %v", err)
	}
	if err := validate(state); err != nil {
		t.Errorf("validate rejects a valid state: %v", err)
	}
}

// A session that uses an SSPL-only feature is valid for Mutascope, although
// Mutagen's validation rejects it in a build without SSPL code.
func TestValidateAcceptsSSPLOnlyConfiguration(t *testing.T) {
	state := validState(t)
	state.Session.Configuration.CompressionAlgorithm = compression.Algorithm_AlgorithmZstandard
	if err := state.EnsureValid(); err == nil {
		t.Fatal("Mutagen accepts Zstandard here, so this test no longer covers the difference")
	}
	if err := validate(state); err != nil {
		t.Errorf("validate rejects a session with Zstandard compression: %v", err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]func(*synchronization.State){
		"unknown version":    func(state *synchronization.State) { state.Session.Version = 99 },
		"nil session":        func(state *synchronization.State) { state.Session = nil },
		"empty identifier":   func(state *synchronization.State) { state.Session.Identifier = "" },
		"invalid identifier": func(state *synchronization.State) { state.Session.Identifier = "not-an-id" },
		"forwarding URL": func(state *synchronization.State) {
			state.Session.Beta = &url.URL{Kind: url.Kind_Forwarding, Protocol: url.Protocol_Local, Path: "tcp:localhost:8080"}
		},
		"nil alpha state":      func(state *synchronization.State) { state.AlphaState = nil },
		"nil beta state":       func(state *synchronization.State) { state.BetaState = nil },
		"nil alpha URL":        func(state *synchronization.State) { state.Session.Alpha = nil },
		"unknown protocol":     func(state *synchronization.State) { state.Session.Beta.Protocol = 99 },
		"SSH URL without host": func(state *synchronization.State) { state.Session.Beta.Host = "" },
	}
	for name, corrupt := range cases {
		t.Run(name, func(t *testing.T) {
			state := validState(t)
			corrupt(state)
			if err := validate(state); err == nil {
				t.Error("validate accepted the state")
			}
		})
	}
	if err := validate(nil); err == nil {
		t.Error("validate accepted a nil state")
	}
}

func TestConvert(t *testing.T) {
	state := validState(t)
	state.Status = synchronization.Status_StagingBeta
	state.LastError = "something failed"
	state.SuccessfulCycles = 12
	state.Session.Configuration.DefaultIgnores = []string{".DS_Store"}
	state.Session.Configuration.Ignores = []string{"node_modules", "!keep"}
	state.Session.Configuration.IgnoreVCSMode = ignore.IgnoreVCSMode_IgnoreVCSModeIgnore
	file := &core.Entry{Kind: core.EntryKind_File, Digest: []byte{1}}
	state.Conflicts = []*core.Conflict{{
		Root:         "media",
		AlphaChanges: []*core.Change{{Path: "media", Old: file}},
		BetaChanges:  []*core.Change{{Path: "media/a", New: file}, {Path: "media/b", Old: file}},
	}}
	state.ExcludedConflicts = 3
	state.AlphaState = &synchronization.EndpointState{
		Connected:            true,
		Scanned:              true,
		Directories:          4,
		Files:                100,
		SymbolicLinks:        2,
		TotalFileSize:        4096,
		ScanProblems:         []*core.Problem{{Path: "a", Error: "unreadable"}},
		ExcludedScanProblems: 5,
	}
	state.BetaState = &synchronization.EndpointState{
		Connected:                  true,
		TransitionProblems:         []*core.Problem{{Path: "b", Error: "denied"}, {Path: "c", Error: "denied"}},
		ExcludedTransitionProblems: 1,
		StagingProgress: &rsync.ReceiverState{
			Path:              "assets/logo.png",
			ReceivedFiles:     7,
			ExpectedFiles:     20,
			TotalReceivedSize: 2048,
		},
	}

	want := session.Session{
		Identifier: state.Session.Identifier,
		Name:       "web",
		Labels:     map[string]string{"host": "example"},
		Alpha: session.Endpoint{
			URL:           localPath(),
			Protocol:      session.ProtocolLocal,
			Path:          localPath(),
			Connected:     true,
			Scanned:       true,
			Directories:   4,
			Files:         100,
			SymbolicLinks: 2,
			TotalFileSize: 4096,
			ScanProblems:  6,
			NamedProblems: []session.Problem{{Path: "a", Error: "unreadable"}},
		},
		Beta: session.Endpoint{
			URL:                "dev@example.com:/srv/web",
			Protocol:           session.ProtocolSSH,
			User:               "dev",
			Host:               "example.com",
			Path:               "/srv/web",
			Connected:          true,
			TransitionProblems: 3,
			NamedProblems:      []session.Problem{{Path: "b", Error: "denied"}, {Path: "c", Error: "denied"}},
			Staging: &session.Staging{
				Path:          "assets/logo.png",
				ReceivedFiles: 7,
				ExpectedFiles: 20,
				ReceivedSize:  2048,
			},
		},
		Mode:             session.ModeTwoWaySafe,
		Status:           session.StatusStagingBeta,
		LastError:        "something failed",
		SuccessfulCycles: 12,
		Conflicts:        4,
		NamedConflicts: []session.Conflict{{
			Path:  "media",
			Alpha: []session.Change{{Path: "media", Kind: session.ChangeDeleted}},
			Beta:  []session.Change{{Path: "media/a", Kind: session.ChangeCreated}, {Path: "media/b", Kind: session.ChangeDeleted}},
		}},
		Ignores:      []string{".DS_Store", "node_modules", "!keep"},
		IgnoreSyntax: "mutagen",
		IgnoreVCS:    true,
		Created:      state.Session.CreationTime.AsTime(),
	}
	if got := convert(state); !reflect.DeepEqual(got, want) {
		t.Errorf("convert() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestConvertManual(t *testing.T) {
	noWatch := &synchronization.Configuration{WatchMode: synchronization.WatchMode_WatchModeNoWatch}
	portable := &synchronization.Configuration{WatchMode: synchronization.WatchMode_WatchModePortable}
	cases := []struct {
		name                 string
		session, alpha, beta *synchronization.Configuration
		want                 bool
	}{
		{"defaults", &synchronization.Configuration{}, &synchronization.Configuration{}, &synchronization.Configuration{}, false},
		{"no-watch for the session", noWatch, &synchronization.Configuration{}, &synchronization.Configuration{}, true},
		{"no-watch on both endpoints", &synchronization.Configuration{}, noWatch, noWatch, true},
		{"no-watch on one endpoint", &synchronization.Configuration{}, noWatch, &synchronization.Configuration{}, false},
		{"an endpoint overrides the session", noWatch, portable, &synchronization.Configuration{}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			state := validState(t)
			state.Session.Configuration = testCase.session
			state.Session.ConfigurationAlpha = testCase.alpha
			state.Session.ConfigurationBeta = testCase.beta
			if got := convert(state).Manual; got != testCase.want {
				t.Errorf("Manual = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestChangeKind(t *testing.T) {
	one := &core.Entry{Kind: core.EntryKind_File, Digest: []byte{1}}
	same := &core.Entry{Kind: core.EntryKind_File, Digest: []byte{1}}
	other := &core.Entry{Kind: core.EntryKind_File, Digest: []byte{2}}
	folder := &core.Entry{Kind: core.EntryKind_Directory}
	cases := []struct {
		before, after *core.Entry
		want          session.ChangeKind
	}{
		{nil, one, session.ChangeCreated},
		{one, nil, session.ChangeDeleted},
		{one, other, session.ChangeChanged},
		{folder, one, session.ChangeChanged},
		{one, same, session.ChangeUnchanged},
		{folder, &core.Entry{Kind: core.EntryKind_Directory}, session.ChangeUnknown},
		{nil, nil, session.ChangeAbsent},
		{nil, &core.Entry{Kind: core.EntryKind_Untracked}, session.ChangeUnsynced},
		{one, &core.Entry{Kind: core.EntryKind_Untracked}, session.ChangeUnsynced},
		{nil, &core.Entry{Kind: core.EntryKind_Problematic, Problem: "denied"}, session.ChangeUnreadable},
	}
	for _, testCase := range cases {
		if got := changeKind(testCase.before, testCase.after); got != testCase.want {
			t.Errorf("changeKind(%v, %v) = %q, want %q", testCase.before, testCase.after, got, testCase.want)
		}
	}
}

func TestConvertMode(t *testing.T) {
	for mode, want := range map[core.SynchronizationMode]session.Mode{
		core.SynchronizationMode_SynchronizationModeDefault:        session.ModeTwoWaySafe,
		core.SynchronizationMode_SynchronizationModeTwoWaySafe:     session.ModeTwoWaySafe,
		core.SynchronizationMode_SynchronizationModeTwoWayResolved: session.ModeTwoWayResolved,
		core.SynchronizationMode_SynchronizationModeOneWaySafe:     session.ModeOneWaySafe,
		core.SynchronizationMode_SynchronizationModeOneWayReplica:  session.ModeOneWayReplica,
	} {
		state := validState(t)
		state.Session.Configuration.SynchronizationMode = mode
		got := convert(state).Mode
		if got != want {
			t.Errorf("mode %v converts to %q, want %q", mode, got, want)
		}
		if oneWay := strings.HasPrefix(string(want), "one-way"); got.OneWay() != oneWay {
			t.Errorf("%q: OneWay() = %v, want %v", got, got.OneWay(), oneWay)
		}
	}
}

func TestConvertDockerDaemon(t *testing.T) {
	cases := []struct {
		environment, parameters map[string]string
		want                    string
	}{
		{nil, nil, ""},
		{map[string]string{"DOCKER_CONTEXT": "production", "DOCKER_TLS_VERIFY": "1"}, nil, "production"},
		{map[string]string{"DOCKER_CONTEXT": "production", "DOCKER_HOST": "tcp://example.com"}, nil, "tcp://example.com"},
		{map[string]string{"DOCKER_HOST": "tcp://example.com"}, map[string]string{"context": "staging"}, "staging"},
		{map[string]string{"DOCKER_CONFIG": "/work/docker"}, map[string]string{"context": "staging"}, "staging in /work/docker"},
		{map[string]string{"DOCKER_CONFIG": "/work/docker"}, map[string]string{"host": "tcp://example.com"}, "tcp://example.com"},
	}
	for _, testCase := range cases {
		state := validState(t)
		state.Session.Beta = &url.URL{
			Kind: url.Kind_Synchronization, Protocol: url.Protocol_Docker, Host: "database", Path: "/data",
			Environment: testCase.environment, Parameters: testCase.parameters,
		}
		if err := validate(state); err != nil {
			t.Fatal(err)
		}
		if got := convert(state).Beta.Docker; got != testCase.want {
			t.Errorf("Docker = %q, want %q", got, testCase.want)
		}
	}
}

// Mutagen must accept the label that groups sessions.
func TestSyncLabelIsValid(t *testing.T) {
	if err := selection.EnsureLabelKeyValid(session.SyncLabel); err != nil {
		t.Errorf("Mutagen rejects the label key %q: %v", session.SyncLabel, err)
	}
}

func TestConvertPaused(t *testing.T) {
	state := validState(t)
	state.Session.Paused = true
	state.Status = synchronization.Status_Disconnected

	got := convert(state)
	if !got.Paused || got.State() != session.StatePaused {
		t.Errorf("Paused = %v, State() = %q, want a paused session", got.Paused, got.State())
	}
}

// TestStatusNamesMatchMutagen fails when Mutagen's spelling of a status
// differs from the constants in the session package.
func TestStatusNamesMatchMutagen(t *testing.T) {
	known := map[synchronization.Status]session.Status{
		synchronization.Status_Disconnected:           session.StatusDisconnected,
		synchronization.Status_HaltedOnRootEmptied:    session.StatusHaltedOnRootEmptied,
		synchronization.Status_HaltedOnRootDeletion:   session.StatusHaltedOnRootDeletion,
		synchronization.Status_HaltedOnRootTypeChange: session.StatusHaltedOnRootTypeChange,
		synchronization.Status_ConnectingAlpha:        session.StatusConnectingAlpha,
		synchronization.Status_ConnectingBeta:         session.StatusConnectingBeta,
		synchronization.Status_Watching:               session.StatusWatching,
		synchronization.Status_Scanning:               session.StatusScanning,
		synchronization.Status_WaitingForRescan:       session.StatusWaitingForRescan,
		synchronization.Status_Reconciling:            session.StatusReconciling,
		synchronization.Status_StagingAlpha:           session.StatusStagingAlpha,
		synchronization.Status_StagingBeta:            session.StatusStagingBeta,
		synchronization.Status_Transitioning:          session.StatusTransitioning,
		synchronization.Status_Saving:                 session.StatusSaving,
	}
	// Every status Mutagen defines must be in the table above.
	for value := range synchronization.Status_name {
		status := synchronization.Status(value)
		want, ok := known[status]
		if !ok {
			t.Errorf("Mutagen status %v has no constant in the session package", status)
			continue
		}
		state := validState(t)
		state.Status = status
		if got := convert(state).Status; got != want {
			t.Errorf("status %v converts to %q, want %q", status, got, want)
		}
	}
}

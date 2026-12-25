package session

import (
	"slices"
	"testing"
)

// part is a session of the sync "shop".
func part(name string, status Status) Session {
	return Session{Identifier: "sync_" + name, Name: name, Status: status, Labels: map[string]string{SyncLabel: "shop"}}
}

func TestGroupSyncs(t *testing.T) {
	broken := part("shop-media", StatusWatching)
	broken.Conflicts = 1
	syncs := GroupSyncs([]Session{
		{Identifier: "sync_docs", Name: "docs", Status: StatusWatching},
		part("shop-code", StatusWatching),
		{Identifier: "sync_unnamed", Status: StatusScanning, Labels: map[string]string{"host": "example"}},
		broken,
		{Identifier: "sync_empty", Name: "empty", Status: StatusWatching, Labels: map[string]string{SyncLabel: ""}},
		{Identifier: "sync_trick", Name: "trick", Status: StatusWatching, Labels: map[string]string{SyncLabel: "sync_docs"}},
	})

	type summary struct {
		id, name string
		sessions []string
	}
	want := []summary{
		{"label:shop", "shop", []string{"shop-media", "shop-code"}},
		{"session:sync_unnamed", "sync_unnamed", []string{"sync_unnamed"}},
		{"session:sync_docs", "docs", []string{"docs"}},
		{"session:sync_empty", "empty", []string{"empty"}},
		{"label:sync_docs", "sync_docs", []string{"trick"}},
	}
	if len(syncs) != len(want) {
		t.Fatalf("got %d syncs, want %d: %+v", len(syncs), len(want), syncs)
	}
	for position, sync := range syncs {
		var labels []string
		for _, item := range sync.Sessions {
			labels = append(labels, item.Label())
		}
		if sync.ID != want[position].id || sync.Name != want[position].name || !slices.Equal(labels, want[position].sessions) {
			t.Errorf("sync %d = %q %q %v, want %+v", position, sync.ID, sync.Name, labels, want[position])
		}
	}

	if empty := GroupSyncs(nil); empty == nil || len(empty) != 0 {
		t.Errorf("GroupSyncs(nil) = %#v, want an empty list", empty)
	}
}

func TestSyncStateAndDetail(t *testing.T) {
	paused := part("shop-old", StatusDisconnected)
	paused.Paused = true
	broken := part("shop-media", StatusWatching)
	broken.Conflicts = 2

	cases := []struct {
		name     string
		sessions []Session
		state    State
		detail   string
	}{
		{"one session needs no name", []Session{broken}, StateProblem, "2 conflicts"},
		{"the worst session decides", []Session{part("shop-code", StatusScanning), broken}, StateProblem, "shop-media: 2 conflicts"},
		{"nothing to say", []Session{part("shop-code", StatusWatching), part("shop-docs", StatusWatching)}, StateIdle, ""},
		{"a paused session does not count", []Session{paused, part("shop-code", StatusWatching)}, StateIdle, ""},
		{"all paused", []Session{paused, paused}, StatePaused, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sync := GroupSyncs(testCase.sessions)[0]
			if got := sync.State(); got != testCase.state {
				t.Errorf("State() = %q, want %q", got, testCase.state)
			}
			if got := sync.Detail(); got != testCase.detail {
				t.Errorf("Detail() = %q, want %q", got, testCase.detail)
			}
		})
	}
}

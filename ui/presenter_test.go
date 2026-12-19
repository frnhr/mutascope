package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// recordingScreen records what a presenter shows.
type recordingScreen struct {
	calls []string
}

func (s *recordingScreen) setIcon(state string)   { s.calls = append(s.calls, "icon "+state) }
func (s *recordingScreen) setTooltip(text string) { s.calls = append(s.calls, "tooltip "+text) }

// draw records the state and, if there are sessions, the first one's detail,
// so that a view with the same state and other sessions is told apart.
func (s *recordingScreen) draw(current view) {
	call := "draw " + current.State
	if len(current.Sessions) > 0 {
		call += " " + current.Sessions[0].Detail
	}
	s.calls = append(s.calls, call)
}

// present runs a presenter over steps and returns what it showed. A step is
// a view to show or, as nil, a replay request.
func present(t *testing.T, steps ...*view) []string {
	t.Helper()
	target := &recordingScreen{}
	presenter := newPresenter(target)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		presenter.run(ctx)
	}()

	for _, step := range steps {
		if step != nil {
			presenter.show(*step)
			continue
		}
		presenter.replay()
		// A replay request waits in a buffer. Once run has taken it, run
		// handles it completely before it takes the next view.
		for deadline := time.Now().Add(5 * time.Second); len(presenter.replays) > 0; {
			if time.Now().After(deadline) {
				t.Fatal("the presenter did not take the replay request")
			}
			time.Sleep(time.Millisecond)
		}
	}
	// A view that differs from every step. Once run has taken it, all the
	// steps have been handled.
	presenter.show(view{State: "end-of-test"})
	cancel()
	<-finished

	end := slices.Index(target.calls, "icon end-of-test")
	if end < 0 {
		t.Fatalf("the presenter did not reach the end of the steps: %v", target.calls)
	}
	return target.calls[:end]
}

func TestPresenterShowsFirstViewInFull(t *testing.T) {
	got := present(t, &view{State: "idle", tooltip: "one"})
	want := []string{"icon idle", "tooltip one", "draw idle"}
	if !slices.Equal(got, want) {
		t.Errorf("shown = %v, want %v", got, want)
	}
}

func TestPresenterSkipsUnchangedView(t *testing.T) {
	idle := view{State: "idle", tooltip: "one"}
	got := present(t, &idle, &idle)
	if want := []string{"icon idle", "tooltip one", "draw idle"}; !slices.Equal(got, want) {
		t.Errorf("shown = %v, want the view once: %v", got, want)
	}
}

// A change inside the list redraws the list and leaves the tray alone.
func TestPresenterTouchesTrayOnlyWhenItChanges(t *testing.T) {
	got := present(t,
		&view{State: "syncing", tooltip: "one", Sessions: []sessionRow{{Detail: "staging-beta 1/9 files"}}},
		&view{State: "syncing", tooltip: "one", Sessions: []sessionRow{{Detail: "staging-beta 2/9 files"}}},
		&view{State: "idle", tooltip: "two"},
	)
	want := []string{
		"icon syncing", "tooltip one", "draw syncing staging-beta 1/9 files",
		"draw syncing staging-beta 2/9 files",
		"icon idle", "tooltip two", "draw idle",
	}
	if !slices.Equal(got, want) {
		t.Errorf("shown = %v, want %v", got, want)
	}
}

// A replay shows the latest view, never an older one, and the tray with it.
func TestPresenterReplaysLatestView(t *testing.T) {
	got := present(t,
		&view{State: "idle", tooltip: "one"},
		&view{State: "problem", tooltip: "two"},
		nil,
	)
	want := []string{
		"icon idle", "tooltip one", "draw idle",
		"icon problem", "tooltip two", "draw problem",
		"icon problem", "tooltip two", "draw problem",
	}
	if !slices.Equal(got, want) {
		t.Errorf("shown = %v, want %v", got, want)
	}
}

func TestPresenterReplayBeforeFirstViewShowsNothing(t *testing.T) {
	if got := present(t, nil); len(got) != 0 {
		t.Errorf("shown = %v, want nothing", got)
	}
}

// After run has ended, show and replay return instead of blocking.
func TestPresenterStopsAcceptingViews(t *testing.T) {
	presenter := newPresenter(&recordingScreen{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	presenter.run(ctx)

	presenter.show(view{State: "idle"})
	presenter.replay()
	presenter.replay()
}

// Views and replay requests arrive on different goroutines. Whatever their
// order, the last thing drawn is the newest view.
func TestPresenterConcurrentReplaysNeverShowOldView(t *testing.T) {
	target := &recordingScreen{}
	presenter := newPresenter(target)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		presenter.run(ctx)
	}()

	const views = 200
	replaying := make(chan struct{})
	go func() {
		defer close(replaying)
		for range views {
			presenter.replay()
		}
	}()
	for number := range views {
		presenter.show(view{State: "syncing", Sessions: []sessionRow{{Detail: strconv.Itoa(number)}}})
	}
	<-replaying
	presenter.show(view{State: "end-of-test"})
	cancel()
	<-finished

	// Every draw shows the newest view of its moment: the numbers never go
	// back.
	newest := -1
	for _, call := range target.calls {
		detail, isDraw := strings.CutPrefix(call, "draw syncing ")
		if !isDraw {
			continue
		}
		number, err := strconv.Atoi(detail)
		if err != nil {
			t.Fatalf("unexpected call %q", call)
		}
		if number < newest {
			t.Fatalf("view %d was drawn after view %d", number, newest)
		}
		newest = number
	}
	if newest != views-1 {
		t.Errorf("the newest view drawn is %d, want %d", newest, views-1)
	}
}

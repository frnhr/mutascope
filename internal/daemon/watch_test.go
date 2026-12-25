package daemon

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	synchronizationsvc "github.com/mutagen-io/mutagen/pkg/service/synchronization"
)

// scriptedLister answers List calls from a script. After the script it fails
// with failAfter, or calls onWait and waits for the context to end, as the
// daemon does while nothing changes.
type scriptedLister struct {
	snapshots       []Snapshot
	failAfter       error
	onWait          func()
	previousIndexes []uint64
	calls           []time.Time
}

func (l *scriptedLister) List(ctx context.Context, _ Query, previousIndex uint64) (Snapshot, error) {
	l.previousIndexes = append(l.previousIndexes, previousIndex)
	l.calls = append(l.calls, time.Now())
	if len(l.snapshots) > 0 {
		next := l.snapshots[0]
		l.snapshots = l.snapshots[1:]
		return next, nil
	}
	if l.failAfter != nil {
		return Snapshot{}, l.failAfter
	}
	if l.onWait != nil {
		l.onWait()
	}
	<-ctx.Done()
	return Snapshot{}, ctx.Err()
}

func TestWatchHandlesEachSnapshotUntilContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	// The watch is cancelled while List waits for the next change.
	lister := &scriptedLister{snapshots: []Snapshot{{Index: 5}, {Index: 6}, {Index: 9}}, onWait: cancel}

	var handled []uint64
	err := Watch(ctx, lister, Query{}, 0, func(snapshot Snapshot) error {
		handled = append(handled, snapshot.Index)
		return nil
	})

	if err != nil {
		t.Errorf("Watch error = %v, want nil when the context ends", err)
	}
	if want := []uint64{5, 6, 9}; !slices.Equal(handled, want) {
		t.Errorf("handled snapshots %v, want %v", handled, want)
	}
	// The first call asks for the current state; each later call waits for a
	// change from the snapshot before it.
	if want := []uint64{0, 5, 6, 9}; !slices.Equal(lister.previousIndexes, want) {
		t.Errorf("previous indexes = %v, want %v", lister.previousIndexes, want)
	}
}

func TestWatchReturnsListError(t *testing.T) {
	listError := errors.New("unable to track state changes")
	lister := &scriptedLister{snapshots: []Snapshot{{Index: 1}}, failAfter: listError}

	handled := 0
	err := Watch(context.Background(), lister, Query{}, 0, func(Snapshot) error {
		handled++
		return nil
	})
	if !errors.Is(err, listError) {
		t.Errorf("Watch error = %v, want the List error", err)
	}
	if handled != 1 {
		t.Errorf("handled %d snapshots, want 1", handled)
	}
}

func TestWatchReturnsHandleError(t *testing.T) {
	handleError := errors.New("unable to write")
	lister := &scriptedLister{snapshots: []Snapshot{{Index: 1}, {Index: 2}}}

	err := Watch(context.Background(), lister, Query{}, 0, func(Snapshot) error {
		return handleError
	})
	if !errors.Is(err, handleError) {
		t.Errorf("Watch error = %v, want the handle error", err)
	}
	if len(lister.previousIndexes) != 1 {
		t.Errorf("List was called %d times, want 1", len(lister.previousIndexes))
	}
}

// The daemon answers at once each time, and handle must still be called at
// most once per interval, starting without a delay.
func TestWatchSpacesHandleCalls(t *testing.T) {
	const interval = 60 * time.Millisecond
	endOfScript := errors.New("end of script")
	lister := &scriptedLister{
		snapshots: []Snapshot{{Index: 1}, {Index: 2}, {Index: 3}},
		failAfter: endOfScript,
	}

	started := time.Now()
	var handled []time.Time
	err := Watch(context.Background(), lister, Query{}, interval, func(Snapshot) error {
		handled = append(handled, time.Now())
		return nil
	})

	if !errors.Is(err, endOfScript) {
		t.Errorf("Watch error = %v, want the end of the script", err)
	}
	if len(handled) != 3 {
		t.Fatalf("handle was called %d times, want 3", len(handled))
	}
	if delay := handled[0].Sub(started); delay >= interval {
		t.Errorf("the first snapshot was handled after %v, want it at once", delay)
	}
	for call := 1; call < len(handled); call++ {
		if gap := handled[call].Sub(handled[call-1]); gap < interval {
			t.Errorf("handle calls %d and %d are %v apart, want at least %v", call-1, call, gap, interval)
		}
	}
}

// A snapshot is not held back for the interval: the next List call is made
// once the interval has passed, so what is handled is the state at that time.
func TestWatchHandlesTheLatestSnapshot(t *testing.T) {
	const interval = 60 * time.Millisecond
	endOfScript := errors.New("end of script")
	lister := &scriptedLister{snapshots: []Snapshot{{Index: 1}, {Index: 2}}, failAfter: endOfScript}

	var handled []time.Time
	err := Watch(context.Background(), lister, Query{}, interval, func(Snapshot) error {
		handled = append(handled, time.Now())
		return nil
	})

	if !errors.Is(err, endOfScript) {
		t.Errorf("Watch error = %v, want the end of the script", err)
	}
	if len(handled) != 2 {
		t.Fatalf("handle was called %d times, want 2", len(handled))
	}
	if gap := lister.calls[1].Sub(handled[0]); gap < interval {
		t.Errorf("List was called again %v after the first handle call, want at least %v", gap, interval)
	}
	if age := handled[1].Sub(lister.calls[1]); age >= interval/2 {
		t.Errorf("the second snapshot was handled %v after List returned it, want at once", age)
	}
}

// quietLister answers the first List call with a snapshot. Later calls that
// wait for a change wait for their context to end, and calls for the current
// state get the next of checks.
type quietLister struct {
	checks          []Snapshot
	checkError      error
	previousIndexes []uint64
}

func (l *quietLister) List(ctx context.Context, _ Query, previousIndex uint64) (Snapshot, error) {
	l.previousIndexes = append(l.previousIndexes, previousIndex)
	switch {
	case len(l.previousIndexes) == 1:
		return Snapshot{Index: 1}, nil
	case previousIndex != 0:
		<-ctx.Done()
		return Snapshot{}, ctx.Err()
	case len(l.checks) > 0:
		next := l.checks[0]
		l.checks = l.checks[1:]
		return next, nil
	default:
		return Snapshot{}, l.checkError
	}
}

func shortQuietLimit(t *testing.T) {
	defaultLimit := quietLimit
	quietLimit = 20 * time.Millisecond
	t.Cleanup(func() { quietLimit = defaultLimit })
}

// Without changes, Watch checks that the daemon still answers, and fails
// when it does not.
func TestWatchChecksQuietDaemon(t *testing.T) {
	shortQuietLimit(t)
	checkError := errors.New("the daemon did not answer")
	lister := &quietLister{checks: []Snapshot{{Index: 1}, {Index: 4}}, checkError: checkError}

	// Bounded, so that a Watch without the check fails the test instead of
	// hanging it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var handled []uint64
	err := Watch(ctx, lister, Query{}, 0, func(snapshot Snapshot) error {
		handled = append(handled, snapshot.Index)
		return nil
	})

	if !errors.Is(err, checkError) {
		t.Errorf("Watch error = %v, want the error of the check", err)
	}
	// The first check finds no change, the second one a change.
	if want := []uint64{1, 4}; !slices.Equal(handled, want) {
		t.Errorf("handled snapshots %v, want %v", handled, want)
	}
	if want := []uint64{0, 1, 0, 1, 0, 4, 0}; !slices.Equal(lister.previousIndexes, want) {
		t.Errorf("previous indexes = %v, want %v", lister.previousIndexes, want)
	}
}

// The quiet limit and the request timeout are timers of the client, not
// deadlines sent to the daemon. The daemon's copy of a deadline can end the
// call first, with an error that does not say that the time was up.
func TestWatchOfQuietDaemonSendsNoDeadline(t *testing.T) {
	shortQuietLimit(t)
	fake, endpoint := startFakeDaemon(t)
	fake.listResponse = &synchronizationsvc.ListResponse{StateIndex: 7}
	fake.waitAfterFirstList = true
	client := connect(t, endpoint)

	// Cancelled, not given a deadline, so that any deadline comes from Watch.
	ctx, cancel := context.WithCancel(context.Background())
	defer time.AfterFunc(300*time.Millisecond, cancel).Stop()
	handled := 0
	err := Watch(ctx, client, Query{}, 0, func(Snapshot) error {
		handled++
		return nil
	})

	if err != nil {
		t.Errorf("Watch error = %v, want nil after a quiet watch", err)
	}
	if handled != 1 {
		t.Errorf("handled %d snapshots, want 1: the checks find no change", handled)
	}
	fake.lock.Lock()
	defer fake.lock.Unlock()
	if len(fake.listRequests) < 4 {
		t.Errorf("the daemon got %d List calls, want the first and at least one check after a wait", len(fake.listRequests))
	}
	if fake.listDeadlines != 0 {
		t.Errorf("%d List calls carried a deadline, want none", fake.listDeadlines)
	}
}

func TestWatchStopsDuringInterval(t *testing.T) {
	// After the first snapshot, Watch waits out the interval before it calls
	// List again. The context ends during that wait.
	lister := &scriptedLister{snapshots: []Snapshot{{Index: 1}, {Index: 2}}}
	ctx, cancel := context.WithCancel(context.Background())

	handled := 0
	finished := make(chan error, 1)
	go func() {
		finished <- Watch(ctx, lister, Query{}, time.Hour, func(Snapshot) error {
			handled++
			time.AfterFunc(20*time.Millisecond, cancel)
			return nil
		})
	}()

	select {
	case err := <-finished:
		if err != nil {
			t.Errorf("Watch error = %v, want nil", err)
		}
		if handled != 1 {
			t.Errorf("handled %d snapshots, want 1", handled)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch kept waiting for the interval after the context ended")
	}
}

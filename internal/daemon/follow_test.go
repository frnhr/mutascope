package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	synchronizationsvc "github.com/mutagen-io/mutagen/pkg/service/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
)

// followUpdates runs a Follower in the background and returns its updates.
// The Follower stops with the test.
func followUpdates(t *testing.T, endpoint string) <-chan Update {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	updates := make(chan Update, 100)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		follower := Follower{Endpoint: endpoint, Retry: 10 * time.Millisecond}
		follower.Run(ctx, func(update Update) { updates <- update })
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("the Follower did not stop when its context ended")
		}
	})
	return updates
}

// nextUpdate returns the next update, or fails the test if none arrives.
func nextUpdate(t *testing.T, updates <-chan Update) Update {
	t.Helper()
	select {
	case update := <-updates:
		return update
	case <-time.After(5 * time.Second):
		t.Fatal("no update arrived")
		return Update{}
	}
}

// expectQuiet fails the test if an update arrives.
func expectQuiet(t *testing.T, updates <-chan Update) {
	t.Helper()
	select {
	case update := <-updates:
		t.Fatalf("unexpected update: %+v", update)
	case <-time.After(100 * time.Millisecond):
	}
}

// awaitSessions returns the next update with sessions. Updates with errors
// before it are expected: they are the daemon being away.
func awaitSessions(t *testing.T, updates <-chan Update) Update {
	t.Helper()
	for {
		if update := nextUpdate(t, updates); update.Err == nil {
			return update
		}
	}
}

// awaitAttempts waits until a fake daemon has seen count connection attempts.
func awaitAttempts(t *testing.T, fake *fakeDaemon, count int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for fake.versionRequests.Load() < count {
		if time.Now().After(deadline) {
			t.Fatalf("the daemon saw %d connection attempts, want %d", fake.versionRequests.Load(), count)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// withOneSession makes a fake daemon answer the first List call with one
// session and keep later calls waiting, as a daemon without changes does.
func withOneSession(t *testing.T, fake *fakeDaemon) {
	t.Helper()
	fake.listResponse = &synchronizationsvc.ListResponse{
		StateIndex:    1,
		SessionStates: []*synchronization.State{validState(t)},
	}
	fake.waitAfterFirstList = true
}

func TestFollowerReportsSessions(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, _ := startFakeDaemonAt(t, endpoint)
	withOneSession(t, fake)

	updates := followUpdates(t, endpoint)
	update := nextUpdate(t, updates)
	if update.Err != nil || len(update.Sessions) != 1 {
		t.Fatalf("update = %+v, want one session and no error", update)
	}
	expectQuiet(t, updates)
}

// Without a daemon the failure is reported once, and the Follower keeps
// trying: it finds a daemon that starts later.
func TestFollowerWaitsForDaemon(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	updates := followUpdates(t, endpoint)

	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrNotRunning) {
		t.Fatalf("update = %+v, want ErrNotRunning", update)
	}
	expectQuiet(t, updates)

	startFakeDaemonAt(t, endpoint, func(fake *fakeDaemon) { withOneSession(t, fake) })
	update := nextUpdate(t, updates)
	if update.Err != nil || len(update.Sessions) != 1 {
		t.Fatalf("update after the daemon started = %+v, want one session", update)
	}
}

func TestFollowerSurvivesDaemonRestart(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, stop := startFakeDaemonAt(t, endpoint)
	withOneSession(t, fake)
	updates := followUpdates(t, endpoint)
	if update := nextUpdate(t, updates); update.Err != nil {
		t.Fatalf("first update = %+v, want sessions", update)
	}

	stop()
	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrConnectionLost) {
		t.Fatalf("update after the daemon stopped = %+v, want ErrConnectionLost", update)
	}
	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrNotRunning) {
		t.Fatalf("update while the daemon is gone = %+v, want ErrNotRunning", update)
	}

	_, stopAgain := startFakeDaemonAt(t, endpoint, func(restarted *fakeDaemon) { withOneSession(t, restarted) })
	update := nextUpdate(t, updates)
	if update.Err != nil || len(update.Sessions) != 1 {
		t.Fatalf("update after the restart = %+v, want one session", update)
	}

	stopAgain()
	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrConnectionLost) {
		t.Fatalf("update after the second stop = %+v, want ErrConnectionLost again", update)
	}
}

// The same failure directly before and directly after a working connection
// is reported both times: sessions in between make it news again.
func TestFollowerReportsSameFailureAgainAfterRecovery(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	_, stop := startFakeDaemonAt(t, endpoint, func(fake *fakeDaemon) {
		withOneSession(t, fake)
		// The first connection attempt loses the daemon; the second works.
		fake.failingVersions.Store(1)
	})
	updates := followUpdates(t, endpoint)

	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrConnectionLost) {
		t.Fatalf("first update = %+v, want ErrConnectionLost", update)
	}
	if update := nextUpdate(t, updates); update.Err != nil {
		t.Fatalf("second update = %+v, want sessions", update)
	}
	stop()
	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrConnectionLost) {
		t.Fatalf("update after the daemon stopped = %+v, want ErrConnectionLost again", update)
	}
}

// A daemon of another version is reported once, however often the Follower
// tries it, and is followed once a matching daemon replaces it.
func TestFollowerReportsVersionMismatch(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, stop := startFakeDaemonAt(t, endpoint)
	fake.version.Minor++
	updates := followUpdates(t, endpoint)

	var mismatch *VersionMismatchError
	if update := nextUpdate(t, updates); !errors.As(update.Err, &mismatch) {
		t.Fatalf("update = %+v, want a VersionMismatchError", update)
	}
	awaitAttempts(t, fake, 4)
	select {
	case update := <-updates:
		t.Fatalf("the same failure was reported again: %+v", update)
	default:
	}

	stop()
	startFakeDaemonAt(t, endpoint, func(matching *fakeDaemon) { withOneSession(t, matching) })
	if update := awaitSessions(t, updates); len(update.Sessions) != 1 {
		t.Fatalf("update from the matching daemon = %+v, want one session", update)
	}
}

// A Follower without a retry pause must not dial in a tight loop.
func TestFollowerDefaultRetry(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, _ := startFakeDaemonAt(t, endpoint)
	fake.version.Minor++

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		Follower{Endpoint: endpoint}.Run(ctx, func(Update) {})
	}()
	awaitAttempts(t, fake, 1)
	time.Sleep(150 * time.Millisecond)
	cancel()
	<-finished

	if attempts := fake.versionRequests.Load(); attempts != 1 {
		t.Errorf("%d connection attempts within 150 ms of the first, want 1", attempts)
	}
}

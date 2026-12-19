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

// Without a daemon the failure is reported once, however often the Follower
// tries again.
func TestFollowerReportsAbsentDaemonOnce(t *testing.T) {
	updates := followUpdates(t, temporaryEndpoint(t))

	if update := nextUpdate(t, updates); !errors.Is(update.Err, ErrNotRunning) {
		t.Fatalf("update = %+v, want ErrNotRunning", update)
	}
	expectQuiet(t, updates)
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

	startFakeDaemonAt(t, endpoint, func(restarted *fakeDaemon) { withOneSession(t, restarted) })
	update := nextUpdate(t, updates)
	if update.Err != nil || len(update.Sessions) != 1 {
		t.Fatalf("update after the restart = %+v, want one session", update)
	}
}

// A daemon of another version is reported, and followed once it is replaced
// by a matching one.
func TestFollowerReportsVersionMismatch(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, stop := startFakeDaemonAt(t, endpoint)
	fake.version.Minor++
	updates := followUpdates(t, endpoint)

	var mismatch *VersionMismatchError
	if update := nextUpdate(t, updates); !errors.As(update.Err, &mismatch) {
		t.Fatalf("update = %+v, want a VersionMismatchError", update)
	}
	expectQuiet(t, updates)

	// The daemon may stop while the Follower is connecting to it, which is
	// reported as a lost connection first.
	stop()
	update := nextUpdate(t, updates)
	if errors.Is(update.Err, ErrConnectionLost) {
		update = nextUpdate(t, updates)
	}
	if !errors.Is(update.Err, ErrNotRunning) {
		t.Fatalf("update after the daemon stopped = %+v, want ErrNotRunning", update)
	}
}

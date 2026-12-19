//go:build integration

package daemon

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/frnhr/mutascope/internal/session"
)

const (
	// patience bounds each wait for the real daemon to reach a state.
	patience = 30 * time.Second
	// testTimeout bounds the whole test. It is well below the default limit
	// of "go test", which ends the process without running any cleanup.
	testTimeout = 3 * time.Minute
	// maximumSocketPath is the longest Unix socket path every supported
	// system accepts.
	maximumSocketPath = 103
)

// TestRealDaemon runs the client against a real Mutagen daemon. It needs the
// mutagen command, of version MutagenVersion, on PATH.
//
// The daemon is a child process with its own data directory, so the test
// never touches the user's daemon or sessions. See startDaemon.
func TestRealDaemon(t *testing.T) {
	// Every call to the daemon and every mutagen command is bound to this
	// context, so that a hang fails the test while its cleanup can still run.
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	// The synchronized folders are created first, so that they are removed
	// last, after the daemon that uses them has stopped.
	alpha, beta := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(alpha, "hello.txt"), "hello")

	dataDirectory, err := os.MkdirTemp("", "mutascope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dataDirectory); err != nil {
			t.Errorf("unable to remove the daemon's data directory: %v", err)
		}
	})
	t.Setenv("MUTAGEN_DATA_DIRECTORY", dataDirectory)
	// Without this, a mutagen command that finds no daemon starts one, and
	// "start" means the user's registered daemon. See startDaemon.
	t.Setenv("MUTAGEN_DISABLE_AUTOSTART", "1")

	endpoint, err := EndpointPath()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(endpoint)) != dataDirectory {
		t.Fatalf("EndpointPath() = %q, want a path in MUTAGEN_DATA_DIRECTORY %q", endpoint, dataDirectory)
	}
	if runtime.GOOS != "windows" && len(endpoint) > maximumSocketPath {
		t.Fatalf("the socket path %q is longer than %d bytes; set TMPDIR to a shorter directory", endpoint, maximumSocketPath)
	}
	stopDaemon := startDaemon(ctx, t, endpoint)

	// The user's global Mutagen configuration must not change the session.
	runMutagen(ctx, t, "sync", "create", "--no-global-configuration", "--mode", "two-way-safe",
		"--name", "integration", "--label", "suite=mutascope", alpha, beta)

	client, err := Connect(ctx, endpoint)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	byName := Query{Specifications: []string{"integration"}}

	synced := waitFor(ctx, t, client, byName, "the first synchronization", func(item session.Session) bool {
		return item.State() == session.StateIdle && item.SuccessfulCycles > 0
	})
	if synced.Name != "integration" || synced.Labels["suite"] != "mutascope" {
		t.Errorf("name = %q, labels = %v", synced.Name, synced.Labels)
	}
	if !synced.Alpha.Connected || !synced.Beta.Connected {
		t.Errorf("connected: alpha = %v, beta = %v, want both", synced.Alpha.Connected, synced.Beta.Connected)
	}
	// Beta's counts come from the scan before the transfer, so only alpha's
	// are known here.
	if synced.Alpha.Files != 1 {
		t.Errorf("alpha files = %d, want 1", synced.Alpha.Files)
	}
	if synced.Alpha.TotalFileSize != uint64(len("hello")) {
		t.Errorf("alpha size = %d, want %d", synced.Alpha.TotalFileSize, len("hello"))
	}
	if _, err := os.Stat(filepath.Join(beta, "hello.txt")); err != nil {
		t.Errorf("the file did not reach beta: %v", err)
	}

	t.Run("label selector", func(t *testing.T) {
		for selector, want := range map[string]int{"suite=mutascope": 1, "suite=other": 0} {
			snapshot, err := client.List(ctx, Query{LabelSelector: selector}, 0)
			if err != nil {
				t.Fatalf("List by %q: %v", selector, err)
			}
			if len(snapshot.Sessions) != want {
				t.Errorf("selector %q matched %d sessions, want %d", selector, len(snapshot.Sessions), want)
			}
		}
	})

	t.Run("unknown session", func(t *testing.T) {
		_, err := client.List(ctx, Query{Specifications: []string{"no-such-session"}}, 0)
		if err == nil || !strings.Contains(err.Error(), `"no-such-session" did not match any sessions`) {
			t.Errorf("List error = %v, want the daemon's own message about the session", err)
		}
	})

	// A file created with different content on both sides while the session
	// is paused is a conflict once it resumes.
	runMutagen(ctx, t, "sync", "pause", "integration")
	waitFor(ctx, t, client, byName, "the pause", func(item session.Session) bool {
		return item.State() == session.StatePaused
	})
	writeFile(t, filepath.Join(alpha, "clash.txt"), "from alpha")
	writeFile(t, filepath.Join(beta, "clash.txt"), "from beta")
	runMutagen(ctx, t, "sync", "resume", "integration")
	conflicted := waitFor(ctx, t, client, byName, "the conflict", func(item session.Session) bool {
		return item.Conflicts > 0
	})
	if conflicted.Conflicts != 1 || conflicted.State() != session.StateProblem {
		t.Errorf("conflicts = %d, state = %q, want 1 conflict and a problem", conflicted.Conflicts, conflicted.State())
	}

	// A List call that waits for a change must fail when the daemon dies.
	// Whether the call is already waiting when the daemon dies cannot be
	// observed here; TestWaitingListFailsWhenDaemonStops covers that exactly.
	snapshot, err := client.List(ctx, byName, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	waiting := make(chan error, 1)
	go func() {
		for index := snapshot.Index; ; {
			next, err := client.List(ctx, byName, index)
			if err != nil {
				waiting <- err
				return
			}
			index = next.Index
		}
	}()
	time.Sleep(200 * time.Millisecond)
	stopDaemon()
	if err := <-waiting; !errors.Is(err, ErrConnectionLost) {
		t.Errorf("waiting List error = %v, want ErrConnectionLost", err)
	}
	if _, err := client.List(ctx, byName, 0); !errors.Is(err, ErrConnectionLost) {
		t.Errorf("List on the old client = %v, want ErrConnectionLost", err)
	}
	if _, err := Connect(ctx, endpoint); !errors.Is(err, ErrNotRunning) {
		t.Errorf("Connect after the daemon stopped = %v, want ErrNotRunning", err)
	}
}

// waitFor watches the one selected session until done accepts it.
func waitFor(ctx context.Context, t *testing.T, client *Client, query Query, what string, done func(session.Session) bool) session.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	var last, found session.Session
	reached := errors.New("reached")
	err := Watch(ctx, client, query, 10*time.Millisecond, func(snapshot Snapshot) error {
		if len(snapshot.Sessions) != 1 {
			t.Fatalf("got %d sessions, want 1", len(snapshot.Sessions))
		}
		last = snapshot.Sessions[0]
		if done(last) {
			found = last
			return reached
		}
		return nil
	})
	if !errors.Is(err, reached) {
		t.Fatalf("gave up waiting for %s (error: %v); last state: %+v", what, err, last)
	}
	return found
}

// startDaemon runs a Mutagen daemon as a child process and waits until it
// answers at endpoint. The returned function stops it, as does the end of the
// test.
//
// It must not use "mutagen daemon start" or "stop". Where the daemon is
// registered with the system (launchd on macOS), those commands start and stop
// the user's registered daemon, whatever MUTAGEN_DATA_DIRECTORY says.
func startDaemon(ctx context.Context, t *testing.T, endpoint string) (stop func()) {
	t.Helper()
	daemon := exec.Command("mutagen", "daemon", "run")
	if err := daemon.Start(); err != nil {
		t.Fatalf("unable to run the mutagen command: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		// Stopping the daemon kills it, so an error is expected here.
		_ = daemon.Wait()
		close(exited)
	}()
	stop = sync.OnceFunc(func() {
		// Killing fails only if the daemon has exited already.
		_ = daemon.Process.Kill()
		<-exited
	})
	t.Cleanup(stop)

	deadline := time.Now().Add(patience)
	for {
		client, err := Connect(ctx, endpoint)
		if err == nil {
			client.Close()
			return stop
		}
		select {
		case <-exited:
			t.Fatalf("the daemon exited before it answered; last error: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("the daemon did not answer: %v", err)
		}
	}
}

// runMutagen runs a mutagen command against the test's daemon and fails the
// test if the command fails or outlives ctx.
func runMutagen(ctx context.Context, t *testing.T, arguments ...string) {
	t.Helper()
	if arguments[0] == "daemon" {
		t.Fatalf("mutagen %v would act on the user's daemon; see startDaemon", arguments)
	}
	output, err := exec.CommandContext(ctx, "mutagen", arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("mutagen %v: %v\n%s", arguments, err, output)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

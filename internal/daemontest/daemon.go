// Package daemontest runs a real Mutagen daemon for tests.
package daemontest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

const (
	// patience bounds the wait for the daemon to answer.
	patience = 30 * time.Second
	// maximumSocketPath is the longest Unix socket path every supported
	// system accepts.
	maximumSocketPath = 103
)

// Daemon is a Mutagen daemon that belongs to one test.
type Daemon struct {
	ctx  context.Context
	test *testing.T
	// Stop kills the daemon. The end of the test does too.
	Stop func()
}

// Start runs a Mutagen daemon as a child process and waits until it answers.
// It needs the mutagen command on PATH. The daemon has a data directory of its
// own, which this test and its child processes use too, so the test never
// touches the user's daemon or sessions.
//
// It must not use "mutagen daemon start" or "stop". Where the daemon is
// registered with the system (launchd on macOS), those commands start and stop
// the user's registered daemon, whatever MUTAGEN_DATA_DIRECTORY says.
//
// Create the folders to synchronize before the call. They are then removed
// after the daemon that uses them has stopped.
func Start(ctx context.Context, t *testing.T) *Daemon {
	t.Helper()
	directory, err := os.MkdirTemp("", "mutascope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(directory); err != nil {
			t.Errorf("unable to remove the daemon's data directory: %v", err)
		}
	})
	if socket := filepath.Join(directory, "daemon", "daemon.sock"); runtime.GOOS != "windows" && len(socket) > maximumSocketPath {
		t.Fatalf("the socket path %q is longer than %d bytes; set TMPDIR to a shorter directory", socket, maximumSocketPath)
	}
	t.Setenv("MUTAGEN_DATA_DIRECTORY", directory)
	// Without this, a mutagen command that finds no daemon starts one, and
	// "start" means the user's registered daemon.
	t.Setenv("MUTAGEN_DISABLE_AUTOSTART", "1")

	process := exec.Command("mutagen", "daemon", "run")
	if err := process.Start(); err != nil {
		t.Fatalf("unable to run the mutagen command: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		// Stopping the daemon kills it, so an error is expected here.
		_ = process.Wait()
		close(exited)
	}()
	stop := sync.OnceFunc(func() {
		// Killing fails only if the daemon has exited already.
		_ = process.Process.Kill()
		<-exited
	})
	t.Cleanup(stop)

	for deadline := time.Now().Add(patience); ; {
		output, err := exec.CommandContext(ctx, "mutagen", "sync", "list").CombinedOutput()
		if err == nil {
			return &Daemon{ctx: ctx, test: t, Stop: stop}
		}
		select {
		case <-exited:
			t.Fatalf("the daemon exited before it answered: %v\n%s", err, output)
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("the daemon did not answer: %v\n%s", err, output)
		}
	}
}

// Mutagen runs a mutagen command against the daemon and fails the test if the
// command fails or outlives the context given to Start.
func (d *Daemon) Mutagen(arguments ...string) {
	d.test.Helper()
	if arguments[0] == "daemon" {
		d.test.Fatalf("mutagen %v would act on the user's daemon; see Start", arguments)
	}
	output, err := exec.CommandContext(d.ctx, "mutagen", arguments...).CombinedOutput() //nolint:gosec // The arguments come from tests.
	if err != nil {
		d.test.Fatalf("mutagen %v: %v\n%s", arguments, err, output)
	}
}

// WriteFile writes a file, and the directories that lead to it.
func WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

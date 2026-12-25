package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
)

// noDaemon is the connector for tests of commands that must not connect.
func noDaemon(context.Context) (sessionSource, error) {
	return nil, errors.New("this command must not connect to the daemon")
}

// execute runs the command line without a daemon and returns its exit code
// and output.
func execute(t *testing.T, arguments ...string) (int, string, string) {
	t.Helper()
	return executeWith(t, noDaemon, arguments...)
}

func executeWith(t *testing.T, connect connector, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), connect, arguments, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	code, stdout, stderr := execute(t, "version")
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %q)", code, ExitOK, stderr)
	}
	if want := "mutascope dev (for Mutagen " + daemon.MutagenVersion + ")\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestVersionJSON(t *testing.T) {
	code, stdout, _ := execute(t, "version", "--json")
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d", code, ExitOK)
	}
	var report versionReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if report.Version != "dev" {
		t.Errorf("version = %q, want %q", report.Version, "dev")
	}
	if report.Mutagen != daemon.MutagenVersion {
		t.Errorf("mutagen = %q, want %q", report.Mutagen, daemon.MutagenVersion)
	}
}

func TestUnknownCommandFails(t *testing.T) {
	code, stdout, stderr := execute(t, "no-such-command")
	if code != ExitFailure {
		t.Errorf("exit code = %d, want %d", code, ExitFailure)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("stderr = %q, want an error line", stderr)
	}
}

// Run must use the arguments it is given, never the process arguments.
func TestNilArgumentsAreNotProcessArguments(t *testing.T) {
	processArguments := os.Args
	os.Args = []string{"mutascope", "no-such-command"}
	t.Cleanup(func() { os.Args = processArguments })

	var stdout, stderr bytes.Buffer
	code := Run(nil, &stdout, &stderr)
	if code != ExitOK {
		t.Errorf("exit code = %d, want %d (stderr: %q)", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Errorf("stdout = %q, want the help text", stdout.String())
	}
}

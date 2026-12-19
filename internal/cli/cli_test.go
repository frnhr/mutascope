package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/frnhr/mutascope/internal/daemon"
)

// run executes the command line and returns its exit code and output.
func run(t *testing.T, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(arguments, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestVersion(t *testing.T) {
	code, stdout, stderr := run(t, "version")
	if code != ExitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %q)", code, ExitOK, stderr)
	}
	if want := "mutascope dev (for Mutagen " + daemon.MutagenVersion + ")\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestVersionJSON(t *testing.T) {
	code, stdout, _ := run(t, "version", "--json")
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
	code, stdout, stderr := run(t, "no-such-command")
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

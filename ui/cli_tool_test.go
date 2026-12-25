package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/frnhr/mutascope/internal/daemontest"
)

// newTestTool returns a CLI tool in a directory of the test, which needs no
// administrator to change.
func newTestTool(t *testing.T) cliTool {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the CLI tool is linked on macOS only")
	}
	directory := t.TempDir()
	tool, found := findCLI(filepath.Join(directory, "It's here", "My Mutascope.app", "Contents", "MacOS", "Mutascope"))
	if !found {
		t.Fatal("the CLI tool was not found")
	}
	daemontest.WriteFile(t, tool.program, "the CLI")
	tool.link = filepath.Join(directory, "local", "bin", "mutascope")
	tool.run = func(_ string, command ...string) error {
		if output, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, output)
		}
		return nil
	}
	return tool
}

func TestInstallCLI(t *testing.T) {
	tool := newTestTool(t)
	if tool.installed() {
		t.Error("installed before the start")
	}
	// The second time changes nothing.
	for range 2 {
		if err := tool.install(); err != nil {
			t.Fatal(err)
		}
		if content, err := os.ReadFile(tool.link); err != nil || string(content) != "the CLI" {
			t.Errorf("the link leads to %q, %v", content, err)
		}
		if !tool.installed() {
			t.Error("not installed after install")
		}
	}
	for range 2 {
		if err := tool.uninstall(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(tool.link); !os.IsNotExist(err) || tool.installed() {
			t.Errorf("still installed after uninstall: %v", err)
		}
	}
	if _, err := os.Stat(tool.program); err != nil {
		t.Errorf("uninstall changed the application: %v", err)
	}
}

func TestInstallCLIReplacesLinkOfMovedApp(t *testing.T) {
	tool := newTestTool(t)
	if err := os.MkdirAll(filepath.Dir(tool.link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/gone/Mutascope"+cliInApp, tool.link); err != nil {
		t.Fatal(err)
	}
	if tool.installed() {
		t.Error("a link to another copy counts as installed")
	}
	if err := tool.install(); err != nil {
		t.Fatal(err)
	}
	if !tool.installed() {
		t.Error("the link was not replaced")
	}
}

func TestInstallCLIKeepsOtherPrograms(t *testing.T) {
	for name, create := range map[string]func(link string) error{
		"file":      func(link string) error { return os.WriteFile(link, []byte("other"), 0o600) },
		"directory": func(link string) error { return os.Mkdir(link, 0o700) },
		"link":      func(link string) error { return os.Symlink("/somewhere/mutascope", link) },
	} {
		t.Run(name, func(t *testing.T) {
			tool := newTestTool(t)
			tool.run = func(string, ...string) error {
				t.Error("changed the other program")
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(tool.link), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := create(tool.link); err != nil {
				t.Fatal(err)
			}
			for _, change := range []func() error{tool.install, tool.uninstall} {
				if err := change(); err == nil || !strings.Contains(err.Error(), "another program") {
					t.Errorf("error = %v", err)
				}
			}
		})
	}
}

// The other program appears while the user is asked for the password.
func TestInstallCLIKeepsProgramThatAppears(t *testing.T) {
	tool := newTestTool(t)
	run := tool.run
	tool.run = func(prompt string, command ...string) error {
		daemontest.WriteFile(t, tool.link, "other")
		return run(prompt, command...)
	}
	if err := tool.install(); err == nil {
		t.Error("no error from install")
	}
	// The link has to be free for uninstall to get to its script.
	if err := os.Remove(tool.link); err != nil {
		t.Fatal(err)
	}
	if err := tool.uninstall(); err != nil {
		t.Error(err)
	}
	if content, err := os.ReadFile(tool.link); err != nil || string(content) != "other" {
		t.Errorf("the other program is now %q, %v", content, err)
	}
}

func TestInstallCLIAfterAppMoved(t *testing.T) {
	tool := newTestTool(t)
	if err := os.Remove(tool.program); err != nil {
		t.Fatal(err)
	}
	if err := tool.install(); err == nil || tool.installed() {
		t.Errorf("installed a link to nothing, error = %v", err)
	}
}

func TestFindCLIOutsidePackage(t *testing.T) {
	if tool, found := findCLI("/tmp/go-build/mutascope-ui"); found {
		t.Errorf("found %q", tool.program)
	}
}

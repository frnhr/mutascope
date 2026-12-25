package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// cliInApp is where the macOS package holds the CLI, whatever the user calls
// the application. It is not beside the application's own executable, because
// the two names differ only by case.
const cliInApp = ".app/Contents/Helpers/mutascope"

// cliLink is the command in the terminal. macOS has its directory on the PATH.
const cliLink = "/usr/local/bin/mutascope"

// These scripts run as root. The user may take a while to allow that, so they
// check again that they replace or remove nothing but a link.
const (
	// A new Mac does not have /usr/local/bin.
	installScript = `/bin/mkdir -p "${2%/*}" && { [ -L "$2" ] || [ ! -e "$2" ]; } && /bin/ln -sfn "$1" "$2"`
	removeScript  = `[ ! -L "$1" ] || /bin/rm "$1"`
)

// errCancelled reports that the user declined to give administrator rights.
var errCancelled = errors.New("cancelled")

// cliTool is the CLI inside the application, and the link that makes it a
// command in the terminal.
type cliTool struct {
	program string
	link    string
	// run runs a command with the rights to change the link. The prompt says
	// what for.
	run func(prompt string, command ...string) error
}

// findCLI returns the CLI tool that belongs to an executable of the
// application, and false if that is not in a macOS package.
func findCLI(executable string) (cliTool, bool) {
	program := filepath.Join(filepath.Dir(executable), "..", "Helpers", "mutascope")
	if !strings.HasSuffix(program, cliInApp) {
		return cliTool{}, false
	}
	return cliTool{program: program, link: cliLink, run: runAsAdministrator}, true
}

// installed reports whether the command in the terminal is this CLI.
func (c cliTool) installed() bool {
	target, err := os.Readlink(c.link)
	return err == nil && target == c.program
}

// install links the CLI. It replaces the link of another copy of the
// application, but nothing else.
func (c cliTool) install() error {
	if err := c.checkLink(); err != nil {
		return err
	}
	if _, err := os.Stat(c.program); errors.Is(err, fs.ErrNotExist) {
		return errors.New("Mutascope has moved since it was started") //nolint:staticcheck // The user sees this sentence.
	} else if err != nil {
		return err
	}
	return c.run("Mutascope wants to install its CLI tool.", "/bin/sh", "-c", installScript, "sh", c.program, c.link)
}

// uninstall removes the link.
func (c cliTool) uninstall() error {
	if err := c.checkLink(); err != nil {
		return err
	}
	return c.run("Mutascope wants to remove its CLI tool.", "/bin/sh", "-c", removeScript, "sh", c.link)
}

// checkLink fails if something else than a link to a Mutascope is in the
// place of the link.
func (c cliTool) checkLink() error {
	if _, err := os.Lstat(c.link); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if target, err := os.Readlink(c.link); err != nil || !strings.HasSuffix(target, cliInApp) {
		return fmt.Errorf("%s is another program", c.link)
	}
	return nil
}

// administratorScript is AppleScript. Its arguments are a prompt and a command.
const administratorScript = `on run arguments
	set command to ""
	repeat with argument in rest of arguments
		set command to command & quoted form of (contents of argument) & " "
	end repeat
	do shell script command with prompt (item 1 of arguments) with administrator privileges
end run`

// runAsAdministrator runs a command as root. macOS asks the user for it.
func runAsAdministrator(prompt string, command ...string) error {
	arguments := append([]string{"-e", administratorScript, prompt}, command...)
	output, err := exec.Command("/usr/bin/osascript", arguments...).CombinedOutput() //nolint:gosec // The commands are those above.
	if err == nil {
		return nil
	}
	// The number is the same in every language of macOS.
	if bytes.Contains(output, []byte("(-128)")) {
		return errCancelled
	}
	return fmt.Errorf("%w: %s", err, bytes.TrimSpace(output))
}

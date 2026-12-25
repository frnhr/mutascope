//go:build desktop

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/frnhr/mutascope/internal/daemontest"
)

// TestDesktop builds the application and runs it on the desktop, against a
// Mutagen daemon of its own. It needs the mutagen command on PATH, and no
// other running Mutascope.
//
// With MUTASCOPE_SCREENSHOTS set to a directory, it saves a picture of the
// whole screen there.
func TestDesktop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	folders := t.TempDir()
	for _, name := range []string{"shop", "shop-media", "docs", "notes"} {
		daemontest.WriteFile(t, filepath.Join(folders, name, "here", "file.txt"), "from here")
	}
	// Another content of the same file is a conflict.
	daemontest.WriteFile(t, filepath.Join(folders, "docs", "there", "file.txt"), "from there")

	binary := filepath.Join(t.TempDir(), "mutascope-ui")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.CommandContext(ctx, "go", "build", "-tags", "production", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("unable to build the application: %v\n%s", err, output)
	}

	mutagen := daemontest.Start(ctx, t)
	create := func(name string, options ...string) {
		arguments := append([]string{"sync", "create", "--no-global-configuration", "--name", name}, options...)
		mutagen.Mutagen(append(arguments, filepath.Join(folders, name, "here"), filepath.Join(folders, name, "there"))...)
	}
	create("shop", "--label", "mutascope.sync=shop")
	create("shop-media", "--label", "mutascope.sync=shop", "--mode", "one-way-safe")
	create("docs")
	create("notes", "--paused")
	mutagen.Mutagen("sync", "flush", "shop", "shop-media", "docs")

	// The pages load and draw also while the window is hidden.
	app := start(ctx, t, binary, "--hidden")
	app.waitFor(`msg="page drawn" view="/dropdown.html docs=1 conflict shop= notes="`)
	app.waitFor(`msg="page drawn" view="/ docs=1 conflict shop=idle notes=paused"`)

	// A second start shows the window of the first and ends.
	second, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	if output, err := exec.CommandContext(second, binary).CombinedOutput(); err != nil {
		t.Errorf("the second start: %v\n%s", err, output)
	}
	app.waitFor(`msg="window visible"`)
	// The page needs a moment to appear in it.
	time.Sleep(2 * time.Second)
	screenshot(ctx, t, "window")

	if log := app.log(); strings.Contains(log, "level=ERROR") {
		t.Error("the application logged errors")
	}
}

// runningApp is a running Mutascope.
type runningApp struct {
	test   *testing.T
	exited chan struct{}

	mutex  sync.Mutex
	output bytes.Buffer
}

func (a *runningApp) Write(data []byte) (int, error) {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	return a.output.Write(data)
}

func (a *runningApp) log() string {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	return a.output.String()
}

// start runs the application until the test ends, and then logs its output.
func start(ctx context.Context, t *testing.T, binary string, arguments ...string) *runningApp {
	t.Helper()
	app := &runningApp{test: t, exited: make(chan struct{})}
	process := exec.CommandContext(ctx, binary, arguments...)
	process.Env = append(os.Environ(), "MUTASCOPE_DEBUG=1")
	process.Stdout, process.Stderr = app, app
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		// The end of the test kills it, so an error is expected here.
		_ = process.Wait()
		close(app.exited)
	}()
	t.Cleanup(func() {
		_ = process.Process.Kill()
		<-app.exited
		t.Logf("output of the application:\n%s", app.log())
	})
	return app
}

// waitFor waits until the application has logged a line that ends in text.
func (a *runningApp) waitFor(text string) {
	a.test.Helper()
	for deadline := time.Now().Add(time.Minute); ; {
		for line := range strings.Lines(a.log()) {
			if strings.HasSuffix(strings.TrimSpace(line), text) {
				return
			}
		}
		select {
		case <-a.exited:
			a.test.Fatalf("the application ended before it logged %s", text)
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			a.test.Fatalf("the application did not log %s", text)
		}
	}
}

// screenshot saves a picture of the screen, if the test was asked to.
func screenshot(ctx context.Context, t *testing.T, name string) {
	t.Helper()
	directory := os.Getenv("MUTASCOPE_SCREENSHOTS")
	if directory == "" {
		return
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, name+".png")

	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(ctx, "screencapture", "-x", path)
	case "windows":
		command = exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", `
			Add-Type -AssemblyName System.Windows.Forms, System.Drawing
			$bounds = [System.Windows.Forms.SystemInformation]::VirtualScreen
			$picture = New-Object System.Drawing.Bitmap $bounds.Width, $bounds.Height
			[System.Drawing.Graphics]::FromImage($picture).CopyFromScreen($bounds.Location, [System.Drawing.Point]::Empty, $bounds.Size)
			$picture.Save('`+path+`')`)
	default:
		command = exec.CommandContext(ctx, "import", "-window", "root", path)
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Errorf("unable to take a screenshot: %v\n%s", err, output)
	}
}

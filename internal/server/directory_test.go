package server

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/frnhr/mutascope/internal/session"
)

const testConfig = `
Host web www
    HostName 192.0.2.10
    User dev

Host web-root
    HostName 192.0.2.10
    User root

Host web-alternate
    HostName 192.0.2.10
    User dev
    Port 2222

Host inside
    HostName 192.0.2.10
    User dev
    ProxyJump gate.example.com

Host route-a route-b
    HostName 192.0.2.20
    User dev
    ProxyCommand ssh %n-gateway -W %h:%p

Host *
    User somebody
`

// testDirectory returns a Directory for a configuration file with content.
func testDirectory(t *testing.T, content string) *Directory {
	t.Helper()
	return &Directory{path: writeConfig(t, t.TempDir(), "config", content), custom: true}
}

func remote(user, host string, port uint32) session.Endpoint {
	return session.Endpoint{Protocol: session.ProtocolSSH, User: user, Host: host, Port: port}
}

// named returns the server of an endpoint after an update.
func named(t *testing.T, directory *Directory, endpoint session.Endpoint) Server {
	t.Helper()
	directory.Locate(endpoint)
	if _, err := directory.Update(context.Background()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	return directory.Locate(endpoint)
}

// These tests run the real ssh, which only prints what it would do.
func TestLocate(t *testing.T) {
	directory := testDirectory(t, testConfig)
	cases := []struct {
		about    string
		endpoint session.Endpoint
		name     string
		address  string
	}{
		{"by its name", remote("", "web", 0), "web", "dev@192.0.2.10"},
		{"by another name of the same host", remote("", "www", 0), "web", "dev@192.0.2.10"},
		{"by its address", remote("dev", "192.0.2.10", 0), "web", "dev@192.0.2.10"},
		{"the name with the same user wins", remote("root", "192.0.2.10", 0), "web-root", "root@192.0.2.10"},
		{"any user of the same machine", remote("ci", "192.0.2.10", 0), "web", "ci@192.0.2.10"},
		{"another port", remote("dev", "192.0.2.10", 2222), "web-alternate", "dev@192.0.2.10:2222"},
		{"the same address behind a jump host", remote("", "inside", 0), "inside", "dev@192.0.2.10"},
		{"a route that depends on the name", remote("", "route-b", 0), "route-b", "dev@192.0.2.20"},
		{"not in the configuration", remote("dev", "other.example.com", 0), "other.example.com", "dev@other.example.com"},
		{"not in the configuration, on another port", remote("dev", "other.example.com", 2222), "other.example.com:2222", "dev@other.example.com:2222"},
		{"with the settings for all hosts", remote("", "other.example.com", 0), "other.example.com", "somebody@other.example.com"},
		{"this computer", session.Endpoint{Protocol: session.ProtocolLocal, Path: "/work"}, "This computer", ""},
		{"a container", session.Endpoint{Protocol: session.ProtocolDocker, Host: "database"}, "database", "docker"},
	}
	for _, testCase := range cases {
		t.Run(testCase.about, func(t *testing.T) {
			got := named(t, directory, testCase.endpoint)
			if got.Name != testCase.name || got.Address != testCase.address {
				t.Errorf("Locate() = %+v, want %q %q", got, testCase.name, testCase.address)
			}
		})
	}
}

func TestServerIdentity(t *testing.T) {
	directory := testDirectory(t, testConfig)
	id := func(endpoint session.Endpoint) string { return named(t, directory, endpoint).ID }

	if id(remote("", "web", 0)) != id(remote("root", "192.0.2.10", 0)) {
		t.Error("two users of one machine are two servers")
	}
	seen := map[string]session.Endpoint{}
	for _, endpoint := range []session.Endpoint{
		remote("", "web", 0),
		remote("dev", "192.0.2.10", 2222),
		remote("", "inside", 0),
		remote("", "route-a", 0),
		remote("", "route-b", 0),
		{Protocol: session.ProtocolDocker, Host: "web"},
		{Protocol: session.ProtocolLocal},
	} {
		if other, known := seen[id(endpoint)]; known {
			t.Errorf("%+v and %+v are one server", endpoint, other)
		}
		seen[id(endpoint)] = endpoint
	}
}

// Before the first update, a server goes by its host name. An update says
// whether it has found anything new.
func TestUpdateReportsChanges(t *testing.T) {
	directory := testDirectory(t, testConfig)
	if changed, err := directory.Update(context.Background()); changed || err != nil {
		t.Errorf("Update without servers = %v, %v, want no change", changed, err)
	}
	got := directory.Locate(remote("dev", "192.0.2.10", 2222))
	if got.Name != "192.0.2.10:2222" || got.Address != "dev@192.0.2.10:2222" {
		t.Errorf("Locate() before the update = %+v, want the host name", got)
	}
	if changed, err := directory.Update(context.Background()); !changed || err != nil {
		t.Errorf("first Update = %v, %v, want a change", changed, err)
	}
	if changed, err := directory.Update(context.Background()); changed || err != nil {
		t.Errorf("second Update = %v, %v, want no change", changed, err)
	}
}

func TestUpdateFollowsTheConfiguration(t *testing.T) {
	folder := t.TempDir()
	directory := &Directory{path: writeConfig(t, folder, "config", "Include parts/*\n"), custom: true}
	host := func(name string) string { return "Host " + name + "\n    HostName 192.0.2.10\n    User dev\n" }
	endpoint := remote("dev", "192.0.2.10", 0)

	if got := named(t, directory, endpoint).Name; got != "192.0.2.10" {
		t.Errorf("name = %q, want the host name", got)
	}
	// OpenSSH takes relative includes from ~/.ssh, whatever -F says, so the
	// include has to be absolute for ssh to read it.
	writeConfig(t, folder, "config", "Include "+filepath.ToSlash(folder)+"/parts/*\n")
	writeConfig(t, folder, "parts/first", host("before"))
	if got := named(t, directory, endpoint).Name; got != "before" {
		t.Errorf("name with an included file = %q, want %q", got, "before")
	}
	writeConfig(t, folder, "parts/a-new-one", host("after"))
	if got := named(t, directory, endpoint).Name; got != "after" {
		t.Errorf("name with another included file = %q, want %q", got, "after")
	}
}

// Without a usable ssh, a server goes by its host name. The failure is
// reported, and ssh is left alone for a while.
func TestUpdateWithoutSSH(t *testing.T) {
	t.Setenv("MUTAGEN_SSH_PATH", t.TempDir())
	directory := testDirectory(t, testConfig)
	endpoint := remote("dev", "192.0.2.10", 0)
	directory.Locate(endpoint)
	if changed, err := directory.Update(context.Background()); changed || err == nil {
		t.Errorf("Update = %v, %v, want an error and no change", changed, err)
	}
	if got := directory.Locate(endpoint).Name; got != "192.0.2.10" {
		t.Errorf("name = %q, want the host name", got)
	}
	if _, err := directory.Update(context.Background()); err != nil {
		t.Errorf("second Update = %v, want no error so soon after the first", err)
	}
}

// A program in the configuration that hangs delays the update, but not for
// long, and Locate not at all.
func TestUpdateIsBounded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a sleep command")
	}
	usual := resolveTimeout
	resolveTimeout = 200 * time.Millisecond
	t.Cleanup(func() { resolveTimeout = usual })

	directory := testDirectory(t, "Match exec \"sleep 20\"\n    User somebody\n")
	endpoint := remote("dev", "192.0.2.10", 0)
	directory.Locate(endpoint)
	finished := make(chan error, 1)
	go func() {
		_, err := directory.Update(context.Background())
		finished <- err
	}()
	time.Sleep(50 * time.Millisecond)
	started := time.Now()
	directory.Locate(endpoint)
	if waited := time.Since(started); waited > 50*time.Millisecond {
		t.Errorf("Locate waited %v for the update", waited)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Update error = %v, want a timeout", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Update did not end")
	}
}

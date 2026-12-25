package server

import (
	"context"
	"errors"
	"os"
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

// locate is the server of one endpoint.
func locate(directory *Directory, endpoint session.Endpoint) Server {
	return directory.Locate([]session.Endpoint{endpoint})(endpoint)
}

// named is the server of one endpoint after an update.
func named(t *testing.T, directory *Directory, endpoint session.Endpoint) Server {
	t.Helper()
	locate(directory, endpoint)
	if _, err := directory.Update(context.Background()); err != nil {
		t.Fatalf("Update: %v", err)
	}
	return locate(directory, endpoint)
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
		{Protocol: session.ProtocolDocker, Host: "web", Docker: "production"},
		{Protocol: session.ProtocolLocal},
	} {
		if other, known := seen[id(endpoint)]; known {
			t.Errorf("%+v and %+v are one server", endpoint, other)
		}
		seen[id(endpoint)] = endpoint
	}
}

// The answers of one call of Locate do not change, and servers that are not
// asked for any more are left alone.
func TestLocateIsASnapshot(t *testing.T) {
	directory := testDirectory(t, testConfig)
	endpoint := remote("dev", "192.0.2.10", 0)
	before := directory.Locate([]session.Endpoint{endpoint})
	if changed, err := directory.Update(context.Background()); !changed || err != nil {
		t.Fatalf("Update = %v, %v, want a change", changed, err)
	}
	if got := before(endpoint).Name; got != "192.0.2.10" {
		t.Errorf("an earlier answer has changed to %q", got)
	}
	if got := locate(directory, endpoint).Name; got != "web" {
		t.Errorf("name = %q, want %q", got, "web")
	}

	directory.Locate([]session.Endpoint{{Protocol: session.ProtocolLocal}})
	t.Setenv("MUTAGEN_SSH_PATH", t.TempDir())
	writeConfig(t, filepath.Dir(directory.path), "config", "Host new\n")
	if changed, err := directory.Update(context.Background()); changed || err != nil {
		t.Errorf("Update without SSH servers = %v, %v, want no use of ssh", changed, err)
	}
}

// Before the first update, a server goes by its host name. An update says
// whether it has found anything new.
func TestUpdateReportsChanges(t *testing.T) {
	directory := testDirectory(t, testConfig)
	if changed, err := directory.Update(context.Background()); changed || err != nil {
		t.Errorf("Update without servers = %v, %v, want no change", changed, err)
	}
	got := locate(directory, remote("dev", "192.0.2.10", 2222))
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
	directory := &Directory{path: filepath.Join(folder, "config"), custom: true}
	host := func(name string) string { return "Host " + name + "\n    HostName 192.0.2.10\n    User dev\n" }
	endpoint := remote("dev", "192.0.2.10", 0)
	expect := func(want string) {
		t.Helper()
		if got := named(t, directory, endpoint).Name; got != want {
			t.Errorf("name = %q, want %q", got, want)
		}
	}

	writeConfig(t, folder, "config", "")
	expect("192.0.2.10")
	writeConfig(t, folder, "config", host("before"))
	expect("before")
	writeConfig(t, folder, "config", host("after"))
	expect("after")

	if runtime.GOOS == "windows" {
		// The ssh of Git for Windows does not see that C:/ starts an absolute
		// path, and it takes others from ~/.ssh.
		return
	}
	writeConfig(t, folder, "config", "Include "+folder+"/parts/*\n")
	expect("192.0.2.10")
	writeConfig(t, folder, "parts/new", host("included"))
	expect("included")
}

// Without a usable ssh, a server goes by its host name. The failure is
// reported, and ssh is left alone for a while.
func TestUpdateWithoutSSH(t *testing.T) {
	t.Setenv("MUTAGEN_SSH_PATH", t.TempDir())
	directory := testDirectory(t, testConfig)
	endpoint := remote("dev", "192.0.2.10", 0)
	locate(directory, endpoint)
	if changed, err := directory.Update(context.Background()); changed || err == nil {
		t.Errorf("Update = %v, %v, want an error and no change", changed, err)
	}
	if got := locate(directory, endpoint).Name; got != "192.0.2.10" {
		t.Errorf("name = %q, want the host name", got)
	}
	if _, err := directory.Update(context.Background()); err != nil {
		t.Errorf("second Update = %v, want no error so soon after the first", err)
	}
}

// A program in the configuration that hangs delays the update, but not for
// long, and Locate not at all. It is not left behind either.
func TestUpdateIsBounded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a sleep command")
	}
	usual := resolveTimeout
	resolveTimeout = 2 * time.Second
	t.Cleanup(func() { resolveTimeout = usual })

	folder := t.TempDir()
	started, ended := filepath.Join(folder, "started"), filepath.Join(folder, "ended")
	exists := func(path string) bool {
		_, err := os.Stat(path)
		return err == nil
	}
	directory := testDirectory(t, "Match exec \"touch "+started+"; sleep 4; touch "+ended+"\"\n    User somebody\n")
	endpoint := remote("dev", "192.0.2.10", 0)
	locate(directory, endpoint)
	finished := make(chan error, 1)
	go func() {
		_, err := directory.Update(context.Background())
		finished <- err
	}()
	for !exists(started) {
		select {
		case err := <-finished:
			t.Fatalf("Update ended before the program had started: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	locate(directory, endpoint)
	select {
	case err := <-finished:
		t.Fatalf("Locate waited for the update, which ended with %v", err)
	default:
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Update error = %v, want a timeout", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Update did not end")
	}
	time.Sleep(4 * time.Second)
	if exists(ended) {
		t.Error("the program went on after the timeout")
	}
}

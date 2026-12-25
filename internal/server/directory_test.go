package server

import (
	"context"
	"os"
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

Host *
    User somebody
`

// testDirectory returns a Directory for a configuration file with content.
func testDirectory(t *testing.T, content string) *Directory {
	t.Helper()
	directory := &Directory{path: writeConfig(t, t.TempDir(), "config", content), custom: true}
	if err := directory.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	return directory
}

func locate(t *testing.T, directory *Directory, endpoint session.Endpoint) Server {
	t.Helper()
	found, err := directory.Locate(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("Locate(%+v): %v", endpoint, err)
	}
	return found
}

// These tests run the real ssh, which only prints what it would do.
func TestLocate(t *testing.T) {
	directory := testDirectory(t, testConfig)
	remote := func(user, host string, port uint32) session.Endpoint {
		return session.Endpoint{Protocol: session.ProtocolSSH, User: user, Host: host, Port: port}
	}
	cases := []struct {
		name     string
		endpoint session.Endpoint
		want     Server
	}{
		{"by its name", remote("", "web", 0), Server{"web", "dev@192.0.2.10"}},
		{"by another name of the same host", remote("", "www", 0), Server{"web", "dev@192.0.2.10"}},
		{"by its address", remote("dev", "192.0.2.10", 0), Server{"web", "dev@192.0.2.10"}},
		{"the name with the same user wins", remote("root", "192.0.2.10", 0), Server{"web-root", "root@192.0.2.10"}},
		{"any user of the same machine", remote("ci", "192.0.2.10", 0), Server{"web", "ci@192.0.2.10"}},
		{"another port", remote("dev", "192.0.2.10", 2222), Server{"web-alternate", "dev@192.0.2.10:2222"}},
		{"the same address behind a jump host", remote("", "inside", 0), Server{"inside", "dev@192.0.2.10"}},
		{"not in the configuration", remote("dev", "other.example.com", 0), Server{"other.example.com", "dev@other.example.com"}},
		{"not in the configuration, on another port", remote("dev", "other.example.com", 2222), Server{"other.example.com:2222", "dev@other.example.com:2222"}},
		{"with the settings for all hosts", remote("", "other.example.com", 0), Server{"other.example.com", "somebody@other.example.com"}},
		{"this computer", session.Endpoint{Protocol: session.ProtocolLocal, Path: "/work"}, ThisComputer},
		{"a container", session.Endpoint{Protocol: session.ProtocolDocker, Host: "database"}, Server{"database", "docker"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := locate(t, directory, testCase.endpoint); got != testCase.want {
				t.Errorf("Locate() = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestRefreshFollowsTheConfiguration(t *testing.T) {
	directory := testDirectory(t, "Host before\n    HostName 192.0.2.10\n    User dev\n")
	endpoint := session.Endpoint{Protocol: session.ProtocolSSH, User: "dev", Host: "192.0.2.10"}
	if got := locate(t, directory, endpoint).Name; got != "before" {
		t.Fatalf("name = %q, want %q", got, "before")
	}

	if err := os.WriteFile(directory.path, []byte("Host after\n    HostName 192.0.2.10\n    User dev\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Some file systems keep time in whole seconds.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(directory.path, later, later); err != nil {
		t.Fatal(err)
	}
	if err := directory.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := locate(t, directory, endpoint).Name; got != "after" {
		t.Errorf("name after a change = %q, want %q", got, "after")
	}
}

// Without a usable ssh, a server goes by its host name, and the failure is
// reported once.
func TestLocateWithoutSSH(t *testing.T) {
	t.Setenv("MUTAGEN_SSH_PATH", t.TempDir())
	directory := &Directory{path: writeConfig(t, t.TempDir(), "config", testConfig), custom: true}
	if err := directory.Refresh(context.Background()); err == nil {
		t.Error("Refresh reported no error")
	}
	endpoint := session.Endpoint{Protocol: session.ProtocolSSH, User: "dev", Host: "192.0.2.10"}
	want := Server{Name: "192.0.2.10", Address: "192.0.2.10"}
	got, err := directory.Locate(context.Background(), endpoint)
	if got != want || err == nil {
		t.Errorf("Locate() = %+v, %v, want %+v and an error", got, err, want)
	}
	if got, err := directory.Locate(context.Background(), endpoint); got != want || err != nil {
		t.Errorf("second Locate() = %+v, %v, want %+v and no error", got, err, want)
	}
}

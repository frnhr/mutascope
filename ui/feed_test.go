package main

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
	"github.com/frnhr/mutascope/internal/session"
)

// slowDirectory knows no names until it is released.
type slowDirectory struct {
	release chan struct{}

	mutex sync.Mutex
	named bool
}

func (d *slowDirectory) Locate([]session.Endpoint) func(session.Endpoint) server.Server {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	named := d.named
	return func(endpoint session.Endpoint) server.Server {
		if named {
			return server.Server{ID: "web", Name: "web"}
		}
		return server.Server{ID: endpoint.Host, Name: endpoint.Host}
	}
}

func (d *slowDirectory) Update(ctx context.Context) (bool, error) {
	select {
	case <-d.release:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	changed := !d.named
	d.named = true
	return changed, nil
}

// A directory that hangs delays names, and no update.
func TestFeedDoesNotWaitForNames(t *testing.T) {
	names := &slowDirectory{release: make(chan struct{})}
	shown := make(chan view, 10)
	feed := newFeed(names, "", func(next view) { shown <- next }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	go feed.run(ctx)

	next := func() view {
		t.Helper()
		select {
		case found := <-shown:
			return found
		case <-time.After(5 * time.Second):
			t.Fatal("no view was shown")
			return view{}
		}
	}
	update := func(status session.Status) {
		feed.put(daemon.Update{Sessions: []session.Session{{Identifier: "sync_1", Alpha: remote("192.0.2.10", "/b"), Beta: remote("192.0.2.10", "/a"), Status: status}}})
	}

	update(session.StatusScanning)
	if got := next(); got.State != "syncing" || got.Servers[0].Name != "192.0.2.10" {
		t.Errorf("first view = %+v, want it with the host name", got)
	}
	update(session.StatusWatching)
	if got := next(); got.State != "idle" || got.Servers[0].Name != "192.0.2.10" {
		t.Errorf("second view = %+v, want it although the names are not there", got)
	}
	close(names.release)
	if got := next(); got.State != "idle" || got.Servers[0].Name != "web" {
		t.Errorf("view after the names = %+v, want the latest update with the name", got)
	}

	cancel()
	<-feed.stopped
	<-feed.named
	update(session.StatusWatching) // Must not block.
}

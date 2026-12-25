package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
	"github.com/frnhr/mutascope/internal/session"
)

// namingInterval is how often the names of servers are looked at again, for
// changes of the SSH configuration.
const namingInterval = 10 * time.Second

// directory is the part of server.Directory that a feed needs.
type directory interface {
	Locate(endpoints []session.Endpoint) func(session.Endpoint) server.Server
	Update(ctx context.Context) (changed bool, err error)
}

// feed turns follower updates into views. It shows an update at once, with the
// server names known so far, and again when there are better ones.
type feed struct {
	directory directory
	viewer    viewer
	show      func(view)
	logger    *slog.Logger

	updates chan daemon.Update
	stopped chan struct{}
	// named is closed when no more names are looked for.
	named chan struct{}
}

func newFeed(names directory, home string, show func(view), logger *slog.Logger) *feed {
	return &feed{
		directory: names,
		viewer:    viewer{locate: names.Locate, home: home},
		show:      show,
		logger:    logger,
		updates:   make(chan daemon.Update),
		stopped:   make(chan struct{}),
		named:     make(chan struct{}),
	}
}

// put hands an update to the feed. It returns once run has taken the update,
// or has ended.
func (f *feed) put(update daemon.Update) {
	select {
	case f.updates <- update:
	case <-f.stopped:
	}
}

// run shows views until ctx ends.
func (f *feed) run(ctx context.Context) {
	defer close(f.stopped)
	// Both hold one request; one that is waiting covers later ones.
	wanted, renamed := make(chan struct{}, 1), make(chan struct{}, 1)
	go f.name(ctx, wanted, renamed)

	var latest *daemon.Update
	for {
		select {
		case <-ctx.Done():
			return
		case update := <-f.updates:
			latest = &update
		case <-renamed:
		}
		// There are no servers to name before the first update.
		if latest != nil {
			f.show(f.viewer.view(*latest))
			request(wanted)
		}
	}
}

// name looks for the names of servers when wanted, and from time to time, and
// says so when it has found any.
func (f *feed) name(ctx context.Context, wanted <-chan struct{}, renamed chan<- struct{}) {
	defer close(f.named)
	ticker := time.NewTicker(namingInterval)
	defer ticker.Stop()
	reported := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-wanted:
		case <-ticker.C:
		}
		changed, err := f.directory.Update(ctx)
		if err != nil && ctx.Err() == nil && err.Error() != reported {
			reported = err.Error()
			f.logger.Error("cannot name all servers", "error", err)
		}
		if changed {
			request(renamed)
		}
	}
}

// request puts a request in a channel that holds one, unless one is waiting.
func request(channel chan<- struct{}) {
	select {
	case channel <- struct{}{}:
	default:
	}
}

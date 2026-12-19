package daemon

import (
	"context"
	"time"

	"github.com/frnhr/mutascope/internal/session"
)

// Update is what a Follower reports: the sessions, or the reason they cannot
// be read right now.
type Update struct {
	// Sessions are the selected sessions. They are valid when Err is nil.
	Sessions []session.Session
	// Err is why the sessions cannot be read, for example ErrNotRunning.
	Err error
}

// Follower reports the sessions of a daemon for as long as it runs, across
// daemon restarts. It is Watch plus connecting, and connecting again.
type Follower struct {
	// Endpoint is the daemon's IPC endpoint; see EndpointPath.
	Endpoint string
	// Query selects the sessions.
	Query Query
	// Interval is the shortest time between two updates with sessions from
	// one connection. The first update after connecting again is not delayed.
	Interval time.Duration
	// Retry is the pause before connecting again after a failure. Zero means
	// DefaultRetry.
	Retry time.Duration
}

// DefaultRetry is the pause before a Follower connects again.
const DefaultRetry = 2 * time.Second

// Run calls handle with the current sessions and then with each change, until
// ctx ends.
//
// When the daemon cannot be reached or goes away, handle gets an Update with
// the error, and Run keeps trying to connect. The same failure is reported
// once, not on every attempt.
func (f Follower) Run(ctx context.Context, handle func(Update)) {
	// Without a pause, a missing daemon would be dialed in a tight loop.
	retry := f.Retry
	if retry <= 0 {
		retry = DefaultRetry
	}

	var reported error
	for {
		err := f.follow(ctx, func(snapshot Snapshot) error {
			reported = nil
			handle(Update{Sessions: snapshot.Sessions})
			return nil
		})
		if ctx.Err() != nil {
			return
		}

		// follow returns nil only when ctx ends, so err is a failure here.
		if reported == nil || err.Error() != reported.Error() {
			reported = err
			handle(Update{Err: err})
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

// follow connects and watches until ctx ends or something fails.
func (f Follower) follow(ctx context.Context, handle func(Snapshot) error) error {
	client, err := Connect(ctx, f.Endpoint)
	if err != nil {
		return err
	}
	defer client.Close()
	return Watch(ctx, client, f.Query, f.Interval, handle)
}

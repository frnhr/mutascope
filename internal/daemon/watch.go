package daemon

import (
	"context"
	"time"
)

// Lister is the part of Client that Watch needs.
type Lister interface {
	List(ctx context.Context, query Query, previousIndex uint64) (Snapshot, error)
}

// Watch passes the current snapshot to handle, and then each later snapshot
// as the daemon reports changes. Calls to handle are at least interval apart,
// so a busy session cannot flood the caller.
//
// Changes less than interval apart are merged: handle gets the state as it is
// when the interval has passed, not each state in between.
//
// Watch returns nil when ctx ends, and the error when List or handle fails.
func Watch(ctx context.Context, lister Lister, query Query, interval time.Duration, handle func(Snapshot) error) error {
	var previousIndex uint64
	var handled time.Time
	for {
		// The interval is waited out before List, not after it, so that the
		// snapshot handled is the latest one.
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval - time.Since(handled)):
		}

		snapshot, err := lister.List(ctx, query, previousIndex)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // The end of ctx is how a watch ends, not a failure.
		}
		if err != nil {
			return err
		}

		if err := handle(snapshot); err != nil {
			return err
		}
		handled = time.Now()
		previousIndex = snapshot.Index
	}
}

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
// Watch returns nil when ctx ends, and the error when List or handle fails.
func Watch(ctx context.Context, lister Lister, query Query, interval time.Duration, handle func(Snapshot) error) error {
	var previousIndex uint64
	var handled time.Time
	for {
		snapshot, err := lister.List(ctx, query, previousIndex)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // The end of ctx is how a watch ends, not a failure.
		}
		if err != nil {
			return err
		}

		// A snapshot that waits here is not replaced by a newer one. The next
		// List call returns at once if the state has moved on meanwhile.
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval - time.Since(handled)):
		}

		if err := handle(snapshot); err != nil {
			return err
		}
		handled = time.Now()
		previousIndex = snapshot.Index
	}
}

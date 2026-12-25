package daemon

import (
	"context"
	"time"
)

// quietLimit is how long Watch waits for a change before it checks that the
// daemon still answers. A daemon that hangs looks like one without changes
// otherwise. Tests shorten it.
var quietLimit = time.Minute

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
// After quietLimit without a change, Watch asks for the current state, which
// fails if the daemon does not answer. handle is not called for that state
// unless it has changed.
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

		snapshot, err := list(ctx, lister, query, previousIndex)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // The end of ctx is how a watch ends, not a failure.
		}
		if err != nil {
			return err
		}
		if previousIndex != 0 && snapshot.Index == previousIndex {
			continue
		}

		if err := handle(snapshot); err != nil {
			return err
		}
		handled = time.Now()
		previousIndex = snapshot.Index
	}
}

// list waits for a change from previousIndex for up to quietLimit, and then
// asks for the current state instead.
func list(ctx context.Context, lister Lister, query Query, previousIndex uint64) (Snapshot, error) {
	if previousIndex == 0 {
		return lister.List(ctx, query, 0)
	}
	waitCtx, cancel := context.WithTimeout(ctx, quietLimit)
	defer cancel()
	snapshot, err := lister.List(waitCtx, query, previousIndex)
	if ctx.Err() != nil || waitCtx.Err() == nil {
		return snapshot, err
	}
	return lister.List(ctx, query, 0)
}

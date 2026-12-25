package main

import (
	"context"
	"reflect"
)

// screen is where views are shown: the tray icon and the front end.
type screen interface {
	setIcon(state string)
	setTooltip(text string)
	draw(current view)
}

// presenter shows views on a screen, one at a time and in order.
//
// Views come from the follower and requests to show the current view again
// come from the front end, on different goroutines. One goroutine, run,
// handles both, so the tray and the front end cannot end up showing different
// views.
type presenter struct {
	screen  screen
	views   chan view
	replays chan struct{}
	stopped chan struct{}
}

func newPresenter(target screen) *presenter {
	return &presenter{
		screen:  target,
		views:   make(chan view),
		replays: make(chan struct{}, 1),
		stopped: make(chan struct{}),
	}
}

// show hands a view to the presenter. It returns once run has taken the view,
// or has ended.
func (p *presenter) show(next view) {
	select {
	case p.views <- next:
	case <-p.stopped:
	}
}

// replay asks for the current view to be shown again, in full. It never
// blocks; a request that is already waiting covers this one.
func (p *presenter) replay() {
	select {
	case p.replays <- struct{}{}:
	default:
	}
}

// run shows views until ctx ends.
func (p *presenter) run(ctx context.Context) {
	defer close(p.stopped)

	var current *view
	for {
		select {
		case <-ctx.Done():
			return

		case next := <-p.views:
			// The daemon also reports changes that do not change the view.
			if current != nil && reflect.DeepEqual(*current, next) {
				continue
			}
			// The tray is touched only when it changes: replacing a native
			// icon is not free on every system.
			if current == nil || current.State != next.State {
				p.screen.setIcon(next.State)
			}
			if current == nil || current.tooltip != next.tooltip {
				p.screen.setTooltip(next.tooltip)
			}
			p.screen.draw(next)
			current = &next

		case <-p.replays:
			if current == nil {
				continue
			}
			// The tray too: it may not have existed yet when the first view
			// was shown.
			p.screen.setIcon(current.State)
			p.screen.setTooltip(current.tooltip)
			p.screen.draw(*current)
		}
	}
}

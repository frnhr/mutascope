package main

import "sync"

// navigation opens the page of a sync in the window. The window can still be
// loading when the dropdown asks for that; it is told once it has loaded.
type navigation struct {
	// show tells the window.
	show func(id string)

	mutex  sync.Mutex
	loaded bool
	wanted string
}

// open shows the sync with an ID, as soon as the window can.
func (n *navigation) open(id string) {
	n.mutex.Lock()
	defer n.mutex.Unlock()
	if !n.loaded {
		n.wanted = id
		return
	}
	n.show(id)
}

// ready says that the window has loaded.
func (n *navigation) ready() {
	n.mutex.Lock()
	defer n.mutex.Unlock()
	n.loaded = true
	if n.wanted != "" {
		n.show(n.wanted)
		n.wanted = ""
	}
}

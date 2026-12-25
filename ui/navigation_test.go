package main

import (
	"slices"
	"testing"
)

func TestNavigationWaitsForTheWindow(t *testing.T) {
	var shown []string
	navigation := &navigation{show: func(id string) { shown = append(shown, id) }}
	navigation.open("first")
	navigation.open("second")
	if len(shown) != 0 {
		t.Errorf("shown before the window has loaded: %q", shown)
	}
	navigation.ready()
	navigation.open("third")
	navigation.ready() // The window loads again.
	if want := []string{"second", "third"}; !slices.Equal(shown, want) {
		t.Errorf("shown = %q, want %q", shown, want)
	}
}

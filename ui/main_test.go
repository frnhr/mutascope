package main

import (
	"regexp"
	"testing"
)

func TestInstanceID(t *testing.T) {
	first, second := instanceID("/one/daemon.sock"), instanceID("/two/daemon.sock")
	if first == second {
		t.Errorf("two daemons share the instance %q", first)
	}
	// What D-Bus accepts as a name.
	if !regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`).MatchString(first) {
		t.Errorf("instance ID %q is not a valid name", first)
	}
}

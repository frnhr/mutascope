// Package server finds out which server a session synchronizes with, and what
// the user calls it. The user's SSH configuration is the only list of servers;
// Mutascope keeps none of its own.
package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mutagen-io/mutagen/pkg/agent/transport"
	"github.com/mutagen-io/mutagen/pkg/ssh"

	"github.com/frnhr/mutascope/internal/session"
)

const (
	// resolveTimeout bounds each run of ssh. It only reads configuration, but
	// a Match exec line in it can run anything.
	resolveTimeout = 5 * time.Second
	// resolveLimit is how many ssh processes run at the same time.
	resolveLimit = 8
	// defaultPort is the SSH port that goes without saying.
	defaultPort = "22"
)

// Server is a place that sessions synchronize with.
type Server struct {
	// Name is what the user calls the server in the SSH configuration, or else
	// its host name or container.
	Name string
	// Address says how to reach it, such as dev@example.com:2222.
	Address string
}

// ThisComputer is the server of a session whose both sides are local.
var ThisComputer = Server{Name: "This computer"}

// target is where ssh connects to for a host.
type target struct {
	user, address, port string
	// via is the jump host or proxy command. The same address behind another
	// one can be another machine.
	via string
}

func (t target) String() string {
	text := t.address
	if t.user != "" {
		text = t.user + "@" + text
	}
	if t.port != "" && t.port != defaultPort {
		text += ":" + t.port
	}
	return text
}

// sameMachine compares targets without their users.
func (t target) sameMachine(other target) bool {
	t.user = other.user
	return t == other
}

// destination is a host as an endpoint names it.
type destination struct {
	user, host string
	port       uint32
}

// Directory names servers after the user's SSH configuration. It is safe for
// concurrent use.
type Directory struct {
	// path is the configuration file. custom means it is not the default one,
	// so ssh has to be told.
	path   string
	custom bool

	mutex sync.Mutex
	// read is when each file of the configuration was last changed, as of the
	// last time it was read.
	read map[string]time.Time
	// names are the hosts of the configuration, with their targets.
	names   []string
	targets map[string]target
	// located remembers the servers found so far.
	located map[destination]Server
}

// NewDirectory returns a Directory for the user's SSH configuration.
func NewDirectory() (*Directory, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("unable to find the home directory: %w", err)
	}
	return &Directory{path: filepath.Join(home, ".ssh", "config")}, nil
}

// Refresh reads the SSH configuration if it has changed since the last call.
// After an error, servers go by their host names.
func (d *Directory) Refresh(ctx context.Context) error {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.read != nil && !d.changed() {
		return nil
	}

	config, err := readConfig(d.path)
	d.read = map[string]time.Time{}
	for _, path := range config.paths {
		d.read[path] = modified(path)
	}
	d.names, d.targets, d.located = config.names, map[string]target{}, map[destination]Server{}
	if err != nil {
		return err
	}
	return d.resolveNames(ctx)
}

// changed reports whether a file of the configuration has changed. A new file
// that matches an Include pattern goes unnoticed until another one changes.
func (d *Directory) changed() bool {
	for path, before := range d.read {
		if !modified(path).Equal(before) {
			return true
		}
	}
	return false
}

// modified is when a file was last changed, or the zero time if there is none.
func modified(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// resolveNames finds the target of every name. A name that ssh cannot resolve
// is left out, and reported.
func (d *Directory) resolveNames(ctx context.Context) error {
	type result struct {
		target target
		err    error
	}
	results := make([]result, len(d.names))
	free := make(chan struct{}, resolveLimit)
	var running sync.WaitGroup
	for index, name := range d.names {
		running.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			results[index].target, results[index].err = d.resolve(ctx, destination{host: name})
		})
	}
	running.Wait()

	var failures []error
	for index, name := range d.names {
		if results[index].err != nil {
			failures = append(failures, results[index].err)
			continue
		}
		d.targets[name] = results[index].target
	}
	return errors.Join(failures...)
}

// Locate finds the server of an endpoint. The Server is usable also with an
// error: it then goes by its host name.
func (d *Directory) Locate(ctx context.Context, endpoint session.Endpoint) (Server, error) {
	switch endpoint.Protocol {
	case session.ProtocolLocal:
		return ThisComputer, nil
	case session.ProtocolSSH:
	default:
		return Server{Name: endpoint.Host, Address: string(endpoint.Protocol)}, nil
	}

	place := destination{endpoint.User, endpoint.Host, endpoint.Port}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if found, known := d.located[place]; known {
		return found, nil
	}
	found, err := d.locate(ctx, place)
	if d.located == nil {
		d.located = map[destination]Server{}
	}
	// A failure is remembered too, so that it is reported once and ssh does
	// not run again for every change of a session.
	d.located[place] = found
	return found, err
}

func (d *Directory) locate(ctx context.Context, place destination) (Server, error) {
	reached, err := d.resolve(ctx, place)
	if err != nil {
		return Server{Name: place.host, Address: place.host}, err
	}
	// The first name wins that leads to the same machine as the same user, or
	// else as any user.
	name := ""
	for _, candidate := range d.names {
		known, resolved := d.targets[candidate]
		if !resolved || !known.sameMachine(reached) {
			continue
		}
		if known == reached {
			name = candidate
			break
		}
		if name == "" {
			name = candidate
		}
	}
	if name == "" {
		name = place.host
		// Another port can be another machine, as behind a router.
		if reached.port != "" && reached.port != defaultPort {
			name += ":" + reached.port
		}
	}
	return Server{Name: name, Address: reached.String()}, nil
}

// resolve asks ssh where it would connect to for a host. It does not connect.
func (d *Directory) resolve(ctx context.Context, place destination) (target, error) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()

	arguments := []string{"-G"}
	if d.custom {
		arguments = append(arguments, "-F", d.path)
	}
	if place.user != "" {
		arguments = append(arguments, "-l", place.user)
	}
	if place.port != 0 {
		arguments = append(arguments, "-p", fmt.Sprint(place.port))
	}
	command, err := ssh.SSHCommand(ctx, append(arguments, "--", place.host)...)
	if err != nil {
		return target{}, err
	}
	// As Mutagen does it. On Windows, no console window appears.
	command.SysProcAttr = transport.ProcessAttributes()
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			err = errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return target{}, fmt.Errorf("unable to resolve the SSH host %q: %w", place.host, err)
	}
	return parseTarget(string(output)), nil
}

// parseTarget reads the output of ssh -G.
func parseTarget(output string) target {
	var result target
	for line := range strings.Lines(output) {
		keyword, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch keyword {
		case "user":
			result.user = value
		case "hostname":
			result.address = value
		case "port":
			result.port = value
		case "proxyjump", "proxycommand":
			if value != "none" {
				result.via = value
			}
		}
	}
	return result
}

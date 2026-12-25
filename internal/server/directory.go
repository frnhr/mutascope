// Package server finds out which server a session synchronizes with, and what
// the user calls it. The user's SSH configuration is the only list of servers;
// Mutascope keeps none of its own.
package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mutagen-io/mutagen/pkg/ssh"

	"github.com/frnhr/mutascope/internal/session"
)

// resolveTimeout bounds each run of ssh. It only reads configuration, but a
// Match exec line in it can run anything. Tests shorten it.
var resolveTimeout = 5 * time.Second

const (
	// resolveLimit is how many ssh processes run at the same time.
	resolveLimit = 8
	// failurePause is how long a host that ssh could not resolve is left alone.
	failurePause = time.Minute
	// defaultPort is the SSH port that goes without saying.
	defaultPort = "22"
)

// Server is a place that sessions synchronize with.
type Server struct {
	// ID identifies the server. Two sessions on the same machine have the same
	// ID, also as different users.
	ID string
	// Name is what the user calls the server in the SSH configuration, or else
	// its host name or container.
	Name string
	// Address says how to reach it, such as dev@example.com:2222.
	Address string
}

// ThisComputer is the server of a session whose both sides are local.
var ThisComputer = Server{ID: "local", Name: "This computer"}

// destination is an SSH host as an endpoint or the configuration names it.
type destination struct {
	user, host string
	port       uint32
}

// server is what to call a destination that is not resolved.
func (d destination) server() Server {
	name := d.host
	if d.port != 0 && fmt.Sprint(d.port) != defaultPort {
		name = fmt.Sprintf("%s:%d", d.host, d.port)
	}
	address := name
	if d.user != "" {
		address = d.user + "@" + name
	}
	return Server{ID: "host " + name, Name: name, Address: address}
}

// Directory names servers after the user's SSH configuration.
//
// Locate answers at once with what is known, and Update finds out the rest. So
// a slow or broken ssh delays names, and nothing else.
//
// It only deals with the servers of the latest call of Locate. When there are
// none, ssh does not run.
type Directory struct {
	// path is the configuration file. custom means it is not the default one,
	// so ssh has to be told.
	path   string
	custom bool

	// mutex guards servers. It is not held while ssh runs.
	mutex sync.Mutex
	// servers are the destinations of the latest call of Locate.
	servers map[destination]Server

	// updating guards the rest, which only Update uses.
	updating sync.Mutex
	// text is the configuration that the names and targets come from.
	text  string
	names []string
	// targets are where destinations and names lead to. A name is a
	// destination with only a host.
	targets map[destination]target
	// failed is when ssh last failed to resolve a destination.
	failed map[destination]time.Time
}

// NewDirectory returns a Directory for the user's SSH configuration.
func NewDirectory() (*Directory, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("unable to find the home directory: %w", err)
	}
	return &Directory{path: filepath.Join(home, ".ssh", "config")}, nil
}

// Locate finds the servers of endpoints. It does not wait: an SSH server goes
// by its host name until Update has found its name.
func (d *Directory) Locate(endpoints []session.Endpoint) func(session.Endpoint) Server {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	servers := map[destination]Server{}
	for _, endpoint := range endpoints {
		if endpoint.Protocol != session.ProtocolSSH {
			continue
		}
		place := destination{endpoint.User, endpoint.Host, endpoint.Port}
		found, known := d.servers[place]
		if !known {
			found = place.server()
		}
		servers[place] = found
	}
	d.servers = servers

	// Update replaces the map and does not change it, so the answers stay the
	// same.
	return func(endpoint session.Endpoint) Server {
		switch endpoint.Protocol {
		case session.ProtocolLocal:
			return ThisComputer
		case session.ProtocolSSH:
			return servers[destination{endpoint.User, endpoint.Host, endpoint.Port}]
		default:
			address := string(endpoint.Protocol)
			if endpoint.Docker != "" {
				address += " " + endpoint.Docker
			}
			return Server{ID: address + " " + endpoint.Host, Name: endpoint.Host, Address: address}
		}
	}
}

// Update finds the names of the servers of the latest call of Locate, and
// reports whether Locate would now answer otherwise. It reads the SSH configuration again
// each time, and runs ssh only for what is new, or what failed a while ago.
func (d *Directory) Update(ctx context.Context) (changed bool, err error) {
	d.updating.Lock()
	defer d.updating.Unlock()
	d.mutex.Lock()
	places := slices.Collect(maps.Keys(d.servers))
	d.mutex.Unlock()
	if len(places) == 0 {
		return false, nil
	}

	config, err := readConfig(d.path)
	if d.targets == nil || config.text != d.text {
		d.text, d.names = config.text, config.names
		d.targets, d.failed = map[destination]target{}, map[destination]time.Time{}
	}
	wanted := places
	for _, name := range d.names {
		wanted = append(wanted, destination{host: name})
	}
	err = errors.Join(err, d.resolveAll(ctx, wanted))

	d.mutex.Lock()
	defer d.mutex.Unlock()
	// The destinations can be others by now.
	servers := maps.Clone(d.servers)
	for _, place := range places {
		if before, wanted := servers[place]; wanted {
			servers[place] = d.server(place)
			changed = changed || servers[place] != before
		}
	}
	d.servers = servers
	return changed, err
}

// resolveAll finds the targets of destinations that have none yet, and returns
// the failures.
func (d *Directory) resolveAll(ctx context.Context, places []destination) error {
	var open []destination
	for _, place := range places {
		_, resolved := d.targets[place]
		if !resolved && time.Since(d.failed[place]) >= failurePause && !slices.Contains(open, place) {
			open = append(open, place)
		}
	}

	var mutex sync.Mutex // guards the results
	var failures []error
	free := make(chan struct{}, resolveLimit)
	var running sync.WaitGroup
	for _, place := range open {
		running.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			if !d.wanted(place) {
				return
			}
			found, err := d.resolve(ctx, place)

			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				failures = append(failures, err)
				d.failed[place] = time.Now()
				return
			}
			d.targets[place] = found
		})
	}
	running.Wait()
	slices.SortFunc(failures, func(first, second error) int { return cmp.Compare(first.Error(), second.Error()) })
	return errors.Join(failures...)
}

// wanted reports whether a destination is still of use: it belongs to the
// latest call of Locate, or it is a name that one of those might have.
func (d *Directory) wanted(place destination) bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if _, located := d.servers[place]; located {
		return true
	}
	return len(d.servers) > 0 && slices.Contains(d.names, place.host)
}

// server names a destination, with the targets known.
func (d *Directory) server(place destination) Server {
	reached, resolved := d.targets[place]
	if !resolved {
		return place.server()
	}
	// The first name wins that leads to the same machine as the same user, or
	// else as any user.
	name := ""
	for _, candidate := range d.names {
		known, resolved := d.targets[destination{host: candidate}]
		if !resolved || known.machine() != reached.machine() {
			continue
		}
		if known.user == reached.user {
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
		if reached.port != defaultPort {
			name += ":" + reached.port
		}
	}
	return Server{ID: reached.machine(), Name: name, Address: reached.String()}
}

// target is where ssh connects to for a destination.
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
	if t.port != defaultPort {
		text += ":" + t.port
	}
	return text
}

// machine identifies the target without its user.
func (t target) machine() string {
	return strings.TrimSpace(fmt.Sprintf("ssh %s %s %s", t.address, t.port, t.via))
}

// resolve asks ssh where it would connect to. It does not connect.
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
	ownTree(command)
	// In case something still keeps the output open.
	command.WaitDelay = time.Second
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			err = errors.New(strings.TrimSpace(string(exit.Stderr)))
		}
		return target{}, fmt.Errorf("unable to resolve the SSH host %q: %w", place.host, err)
	}
	return parseTarget(string(output), place.host), nil
}

// parseTarget reads what ssh -G prints about host.
func parseTarget(output, host string) target {
	var result target
	alias := host
	for line := range strings.Lines(output) {
		keyword, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch keyword {
		case "user":
			result.user = value
		case "hostname":
			result.address = value
		case "port":
			result.port = value
		case "hostkeyalias":
			alias = value
		case "proxyjump", "proxycommand":
			if value != "none" {
				result.via = value
			}
		}
	}
	// ssh prints the route with its tokens. Those that can differ between two
	// names of the same address have to be filled in.
	result.via = strings.NewReplacer("%%", "%%", "%n", host, "%k", alias, "%r", result.user).Replace(result.via)
	return result
}

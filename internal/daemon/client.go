// Package daemon reads session state from a running Mutagen daemon over the
// daemon's own gRPC API. It never starts the daemon.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/mutagen-io/mutagen/pkg/filesystem"
	"github.com/mutagen-io/mutagen/pkg/grpcutil"
	"github.com/mutagen-io/mutagen/pkg/ipc"
	"github.com/mutagen-io/mutagen/pkg/mutagen"
	"github.com/mutagen-io/mutagen/pkg/selection"
	daemonsvc "github.com/mutagen-io/mutagen/pkg/service/daemon"
	synchronizationsvc "github.com/mutagen-io/mutagen/pkg/service/synchronization"

	"github.com/frnhr/mutascope/internal/session"
)

// MutagenVersion is the Mutagen version this build can talk to.
var MutagenVersion = mutagen.Version

// connectTimeout bounds connecting and the version check. It is local IPC, so
// a daemon that needs longer is not working. Tests shorten it.
var connectTimeout = 2 * time.Second

// requestTimeout bounds a List call that does not wait for a change. It is
// longer than connectTimeout because the answer grows with the sessions.
// Tests shorten it.
var requestTimeout = 10 * time.Second

// ErrNotRunning means no Mutagen daemon listens at the endpoint: the endpoint
// does not exist, or a daemon that is gone left it behind.
var ErrNotRunning = errors.New("the Mutagen daemon is not running (start it with \"mutagen daemon start\")")

// ErrConnectionLost means the daemon was reachable and no longer is. The
// Client is of no further use; connect again.
//
// It is reported for every gRPC "unavailable" error. A daemon could send that
// status over a working connection, though Mutagen 0.18 does not; connecting
// again is the right reaction then too.
var ErrConnectionLost = errors.New("the connection to the Mutagen daemon was lost")

// VersionMismatchError means the daemon is not the Mutagen version this build
// can talk to.
type VersionMismatchError struct {
	Daemon string
	Built  string
}

func (e *VersionMismatchError) Error() string {
	return fmt.Sprintf(
		"the Mutagen daemon is version %s, but this mutascope works with Mutagen %s only",
		e.Daemon, e.Built,
	)
}

// EndpointPath is the path of the daemon's IPC endpoint. It honors
// MUTAGEN_DATA_DIRECTORY, as Mutagen does, and creates nothing.
func EndpointPath() (string, error) {
	directory, err := filesystem.Mutagen(false, filesystem.MutagenDaemonDirectoryName)
	if err != nil {
		return "", fmt.Errorf("unable to compute the Mutagen daemon directory: %w", err)
	}
	return filepath.Join(directory, "daemon.sock"), nil
}

// Client is one connection to a Mutagen daemon.
//
// A Client never reconnects. A daemon that restarted may be another version,
// and its state indexes start over, so a lost connection ends the Client: List
// fails with ErrConnectionLost, and the caller connects again.
type Client struct {
	transport       net.Conn
	connection      *grpc.ClientConn
	synchronization synchronizationsvc.SynchronizationClient
}

// Connect connects to the daemon at endpoint and checks its version.
func Connect(ctx context.Context, endpoint string) (*Client, error) {
	// The timeout covers dialing and the version check. It does not outlive
	// Connect: a context only bounds the dial, not the connection it yields.
	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	transport, err := ipc.DialContext(connectCtx, endpoint)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ECONNREFUSED) && isSocket(endpoint):
			return nil, ErrNotRunning
		default:
			return nil, fmt.Errorf("unable to connect to the Mutagen daemon at %s: %w", endpoint, err)
		}
	}

	// The target is a placeholder: gRPC gets the connection made above, so it
	// never has to parse a filesystem path.
	connection, err := grpc.NewClient(
		"passthrough:///mutagen-daemon",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(singleUseDialer(transport)),
		// gRPC closes an idle connection after 30 minutes and would dial
		// again on the next call, which the dialer refuses.
		grpc.WithIdleTimeout(0),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(grpcutil.MaximumMessageSize),
			grpc.MaxCallRecvMsgSize(grpcutil.MaximumMessageSize),
		),
	)
	if err != nil {
		transport.Close()
		return nil, fmt.Errorf("unable to create the daemon client: %w", err)
	}

	client := &Client{
		transport:       transport,
		connection:      connection,
		synchronization: synchronizationsvc.NewSynchronizationClient(connection),
	}
	if err := checkVersion(connectCtx, connection); err != nil {
		client.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return client, nil
}

// isSocket reports whether path is a Unix socket. A refused connection means
// "no daemon" only for a socket: Linux also refuses a connection to a regular
// file, and that is a broken endpoint, not an absent daemon.
func isSocket(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&fs.ModeSocket != 0
}

// singleUseDialer hands transport to gRPC once. gRPC dials again when a
// connection breaks; refusing that is what keeps a Client from reconnecting.
func singleUseDialer(transport net.Conn) func(context.Context, string) (net.Conn, error) {
	var used atomic.Bool
	return func(context.Context, string) (net.Conn, error) {
		if used.Swap(true) {
			return nil, ErrConnectionLost
		}
		return transport, nil
	}
}

// checkVersion makes the first call to the daemon. ctx carries the connect
// timeout.
func checkVersion(ctx context.Context, connection *grpc.ClientConn) error {
	response, err := daemonsvc.NewDaemonClient(connection).Version(ctx, &daemonsvc.VersionRequest{})
	if err != nil {
		switch status.Code(err) {
		case codes.DeadlineExceeded:
			return fmt.Errorf("the Mutagen daemon did not answer within %v", connectTimeout)
		case codes.Unavailable:
			// The daemon went away between the dial and its answer.
			return ErrConnectionLost
		}
		return fmt.Errorf("unable to query the daemon version: %w", grpcutil.PeelAwayRPCErrorLayer(err))
	}

	matches := response.Major == mutagen.VersionMajor &&
		response.Minor == mutagen.VersionMinor &&
		response.Patch == mutagen.VersionPatch &&
		response.Tag == mutagen.VersionTag
	if !matches {
		daemonVersion := fmt.Sprintf("%d.%d.%d", response.Major, response.Minor, response.Patch)
		if response.Tag != "" {
			daemonVersion += "-" + response.Tag
		}
		return &VersionMismatchError{Daemon: daemonVersion, Built: MutagenVersion}
	}
	return nil
}

// withTimer returns a context that is cancelled after timeout, a function that
// reports whether that has happened, and one that releases the timer.
//
// A deadline would do the same, but gRPC sends a deadline to the daemon. The
// daemon's copy can expire first and end the call with its own error, such as
// "context canceled", which does not say that the time was up.
func withTimer(ctx context.Context, timeout time.Duration) (context.Context, func() bool, func()) {
	timerCtx, cancel := context.WithCancel(ctx)
	var expired atomic.Bool
	timer := time.AfterFunc(timeout, func() {
		expired.Store(true)
		cancel()
	})
	stop := func() {
		timer.Stop()
		cancel()
	}
	return timerCtx, expired.Load, stop
}

// Close closes the connection.
func (c *Client) Close() error {
	err := c.connection.Close()
	// gRPC closes the transport only if it has taken it from the dialer, so
	// close it here too. Closing it twice is harmless.
	c.transport.Close()
	return err
}

// Query selects sessions the way Mutagen does. The zero value selects all.
type Query struct {
	// Specifications are session names or identifiers.
	Specifications []string
	// LabelSelector is a Mutagen label selector.
	LabelSelector string
}

// Snapshot is the state of the selected sessions at one moment.
type Snapshot struct {
	// Index identifies this state. Pass it to the next List call to wait for
	// a change.
	Index    uint64
	Sessions []session.Session
}

// List returns the state of the selected sessions. With previousIndex 0 it
// returns at once, or fails after requestTimeout. With the Index of an earlier
// Snapshot it waits until the daemon's state changes, or until ctx ends.
//
// The index counts changes to any session of the daemon, selected or not. A
// call that waited can therefore return sessions equal to the ones before, and
// an index is only meaningful to the Client it came from.
func (c *Client) List(ctx context.Context, query Query, previousIndex uint64) (Snapshot, error) {
	request := &synchronizationsvc.ListRequest{
		Selection: &selection.Selection{
			All:            len(query.Specifications) == 0 && query.LabelSelector == "",
			Specifications: query.Specifications,
			LabelSelector:  query.LabelSelector,
		},
		PreviousStateIndex: previousIndex,
	}
	if err := request.Selection.EnsureValid(); err != nil {
		return Snapshot{}, fmt.Errorf("invalid session selection: %w", err)
	}
	// The daemon waits for a change before it looks at the selection, so a
	// malformed selector must be rejected here or the call may never return.
	if query.LabelSelector != "" {
		if _, err := selection.ParseLabelSelector(query.LabelSelector); err != nil {
			return Snapshot{}, fmt.Errorf("invalid label selector: %w", err)
		}
	}

	callCtx, timedOut := ctx, func() bool { return false }
	if previousIndex == 0 {
		var stop func()
		callCtx, timedOut, stop = withTimer(ctx, requestTimeout)
		defer stop()
	}
	response, err := c.synchronization.List(callCtx, request)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return Snapshot{}, ctx.Err()
		case timedOut():
			return Snapshot{}, fmt.Errorf("the Mutagen daemon did not answer within %v", requestTimeout)
		case status.Code(err) == codes.Unavailable:
			return Snapshot{}, ErrConnectionLost
		default:
			return Snapshot{}, fmt.Errorf("unable to list sessions: %w", grpcutil.PeelAwayRPCErrorLayer(err))
		}
	}
	sessions := make([]session.Session, len(response.SessionStates))
	for index, state := range response.SessionStates {
		if err := validate(state); err != nil {
			return Snapshot{}, fmt.Errorf("the daemon sent an invalid session list: %w", err)
		}
		sessions[index] = convert(state)
	}
	return Snapshot{Index: response.StateIndex, Sessions: sessions}, nil
}

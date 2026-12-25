package daemon

import (
	"context"
	"errors"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mutagen-io/mutagen/pkg/ipc"
	synchronizationsvc "github.com/mutagen-io/mutagen/pkg/service/synchronization"
	"github.com/mutagen-io/mutagen/pkg/synchronization"
)

func TestConnectWithoutEndpoint(t *testing.T) {
	_, err := Connect(context.Background(), temporaryEndpoint(t))
	if !errors.Is(err, ErrNotRunning) {
		t.Errorf("Connect error = %v, want ErrNotRunning", err)
	}
}

// staleEndpoint returns an endpoint left behind by a daemon that is gone.
func staleEndpoint(t *testing.T) string {
	t.Helper()
	endpoint := temporaryEndpoint(t)
	if runtime.GOOS == "windows" {
		// On Windows the endpoint is a file holding the name of a pipe.
		if err := os.WriteFile(endpoint, []byte(`\\.\pipe\mutascope-test-no-such-pipe`), 0o600); err != nil {
			t.Fatal(err)
		}
		return endpoint
	}
	// Elsewhere it is a socket that nothing listens on.
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: endpoint, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false)
	listener.Close()
	return endpoint
}

func TestConnectWithStaleEndpoint(t *testing.T) {
	_, err := Connect(context.Background(), staleEndpoint(t))
	if !errors.Is(err, ErrNotRunning) {
		t.Errorf("Connect error = %v, want ErrNotRunning", err)
	}
}

// A failure that does not mean "no daemon" must be reported as itself, not
// as an instruction to start the daemon.
func TestConnectReportsOtherFailures(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a regular file is a valid endpoint record on Windows")
	}
	endpoint := temporaryEndpoint(t)
	if err := os.WriteFile(endpoint, []byte("not a socket"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Connect(context.Background(), endpoint)
	if err == nil || errors.Is(err, ErrNotRunning) {
		t.Fatalf("Connect error = %v, want an error other than ErrNotRunning", err)
	}
	if !strings.Contains(err.Error(), endpoint) {
		t.Errorf("error %q does not name the endpoint", err)
	}
}

func TestConnectWithEndedContext(t *testing.T) {
	_, endpoint := startFakeDaemon(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Connect(ctx, endpoint)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Connect error = %v, want context.Canceled", err)
	}
}

// A listener that accepts a connection and never answers.
func TestConnectTimesOut(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	listener, err := ipc.NewListener(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	// A Windows pipe is only connectable while Accept runs.
	accepted := make(chan net.Conn, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			close(accepted)
			return
		}
		accepted <- connection
	}()
	t.Cleanup(func() {
		listener.Close()
		if connection := <-accepted; connection != nil {
			connection.Close()
		}
	})

	defaultTimeout := connectTimeout
	connectTimeout = 100 * time.Millisecond
	t.Cleanup(func() { connectTimeout = defaultTimeout })

	_, err = Connect(context.Background(), endpoint)
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("Connect error = %v, want a timeout error", err)
	}
	if errors.Is(err, ErrNotRunning) {
		t.Error("a daemon that does not answer was reported as not running")
	}
}

// A daemon that restarts may be another version, so a Client must not reach
// the new daemon through the old connection.
func TestClientDoesNotReconnect(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	_, stop := startFakeDaemonAt(t, endpoint)
	client := connect(t, endpoint)
	if _, err := client.List(context.Background(), Query{}, 0); err != nil {
		t.Fatalf("List before the restart: %v", err)
	}

	stop()
	restarted, _ := startFakeDaemonAt(t, endpoint)

	_, err := client.List(context.Background(), Query{}, 0)
	if !errors.Is(err, ErrConnectionLost) {
		t.Errorf("List error = %v, want ErrConnectionLost", err)
	}
	if len(restarted.listRequests) != 0 {
		t.Error("the client reached the restarted daemon")
	}
	// A new client works, and reaches the restarted daemon.
	if _, err := connect(t, endpoint).List(context.Background(), Query{}, 0); err != nil {
		t.Errorf("List on a new client after the restart: %v", err)
	}
	if len(restarted.listRequests) != 1 {
		t.Errorf("the restarted daemon got %d requests, want 1", len(restarted.listRequests))
	}
}

func TestConnectVersionMismatch(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	fake.version.Minor++

	_, err := Connect(context.Background(), endpoint)
	var mismatch *VersionMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("Connect error = %v, want a VersionMismatchError", err)
	}
	if mismatch.Built != MutagenVersion {
		t.Errorf("Built = %q, want %q", mismatch.Built, MutagenVersion)
	}
	if mismatch.Daemon == MutagenVersion || mismatch.Daemon == "" {
		t.Errorf("Daemon = %q, want the fake daemon's different version", mismatch.Daemon)
	}
	if !strings.Contains(err.Error(), mismatch.Daemon) || !strings.Contains(err.Error(), mismatch.Built) {
		t.Errorf("error %q does not name both versions", err)
	}
}

func TestListSelectsAllByDefault(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	fake.listResponse = &synchronizationsvc.ListResponse{StateIndex: 7}
	client := connect(t, endpoint)

	snapshot, err := client.List(context.Background(), Query{}, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if snapshot.Index != 7 {
		t.Errorf("Index = %d, want 7", snapshot.Index)
	}
	if len(snapshot.Sessions) != 0 {
		t.Errorf("Sessions = %v, want none", snapshot.Sessions)
	}
	request := fake.listRequests[0]
	if !request.Selection.All {
		t.Error("Selection.All = false, want true for an empty query")
	}
	if request.PreviousStateIndex != 0 {
		t.Errorf("PreviousStateIndex = %d, want 0", request.PreviousStateIndex)
	}
}

func TestListPassesQueryAndIndex(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	client := connect(t, endpoint)

	query := Query{Specifications: []string{"web", "api"}}
	if _, err := client.List(context.Background(), query, 42); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := client.List(context.Background(), Query{LabelSelector: "host=c1"}, 0); err != nil {
		t.Fatalf("List: %v", err)
	}

	byName, byLabel := fake.listRequests[0], fake.listRequests[1]
	if byName.Selection.All || strings.Join(byName.Selection.Specifications, ",") != "web,api" {
		t.Errorf("selection by name = %v", byName.Selection)
	}
	if byName.PreviousStateIndex != 42 {
		t.Errorf("PreviousStateIndex = %d, want 42", byName.PreviousStateIndex)
	}
	if byLabel.Selection.All || byLabel.Selection.LabelSelector != "host=c1" {
		t.Errorf("selection by label = %v", byLabel.Selection)
	}
}

func TestListRejectsInvalidQuery(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	client := connect(t, endpoint)

	query := Query{Specifications: []string{"web"}, LabelSelector: "host=c1"}
	if _, err := client.List(context.Background(), query, 0); err == nil {
		t.Error("List accepted names together with a label selector")
	}
	if len(fake.listRequests) != 0 {
		t.Error("an invalid query reached the daemon")
	}
}

func TestListReportsDaemonError(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	fake.listError = status.Error(codes.Unknown, "unable to locate requested sessions")
	client := connect(t, endpoint)

	_, err := client.List(context.Background(), Query{Specifications: []string{"missing"}}, 0)
	if err == nil || !strings.Contains(err.Error(), "unable to locate requested sessions") {
		t.Errorf("List error = %v, want the daemon's message", err)
	}
	if strings.Contains(err.Error(), "rpc error") {
		t.Errorf("List error %q still carries the gRPC wrapping", err)
	}
}

func TestListConvertsSessions(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	state := validState(t)
	fake.listResponse = &synchronizationsvc.ListResponse{
		StateIndex:    3,
		SessionStates: []*synchronization.State{state},
	}
	client := connect(t, endpoint)

	snapshot, err := client.List(context.Background(), Query{}, 0)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(snapshot.Sessions) != 1 {
		t.Fatalf("got %d sessions, want 1", len(snapshot.Sessions))
	}
	if got := snapshot.Sessions[0].Identifier; got != state.Session.Identifier {
		t.Errorf("Identifier = %q, want %q", got, state.Session.Identifier)
	}
}

func TestListRejectsInvalidResponse(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	state := validState(t)
	state.BetaState = nil
	fake.listResponse = &synchronizationsvc.ListResponse{
		SessionStates: []*synchronization.State{state},
	}
	client := connect(t, endpoint)

	_, err := client.List(context.Background(), Query{}, 0)
	if err == nil || !strings.Contains(err.Error(), "invalid session list") {
		t.Errorf("List error = %v, want an invalid session list error", err)
	}
}

func TestListRejectsMalformedLabelSelector(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	client := connect(t, endpoint)

	_, err := client.List(context.Background(), Query{LabelSelector: "host in"}, 0)
	if err == nil || !strings.Contains(err.Error(), "invalid label selector") {
		t.Errorf("List error = %v, want an invalid label selector error", err)
	}
	if len(fake.listRequests) != 0 {
		t.Error("a malformed label selector reached the daemon")
	}
}

// A List call that waits for a change must end, on both sides, when its
// context ends.
func TestWaitingListStopsWhenContextEnds(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	fake.listArrived = make(chan struct{}, 1)
	fake.listCancelled = make(chan struct{}, 1)
	client := connect(t, endpoint)

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() {
		_, err := client.List(ctx, Query{}, 1)
		finished <- err
	}()

	const patience = 5 * time.Second
	select {
	case <-fake.listArrived:
	case <-time.After(patience):
		t.Fatal("the List call did not reach the daemon")
	}
	select {
	case err := <-finished:
		t.Fatalf("List returned before its context ended: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("List error = %v, want context.Canceled", err)
		}
	case <-time.After(patience):
		t.Fatal("List kept waiting after its context ended")
	}
	select {
	case <-fake.listCancelled:
	case <-time.After(patience):
		t.Fatal("the daemon was not told that the call ended")
	}
}

// A daemon that accepted the connection but does not answer must not hang a
// List call that asks for the current state. One that waits for a change has
// no such limit.
func TestImmediateListTimesOut(t *testing.T) {
	fake, endpoint := startFakeDaemon(t)
	fake.listArrived = make(chan struct{}, 2)
	fake.listCancelled = make(chan struct{}, 2)
	client := connect(t, endpoint)

	defaultTimeout := requestTimeout
	requestTimeout = 100 * time.Millisecond
	t.Cleanup(func() { requestTimeout = defaultTimeout })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waiting := make(chan error, 1)
	go func() {
		_, err := client.List(ctx, Query{}, 1)
		waiting <- err
	}()
	select {
	case <-fake.listArrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting List call did not reach the daemon")
	}

	// Bounded, so that a List call without a timeout fails the test instead of
	// hanging it.
	bounded, cancelBounded := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelBounded()
	_, err := client.List(bounded, Query{}, 0)
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Errorf("List error = %v, want a timeout error", err)
	}
	if errors.Is(err, ErrConnectionLost) {
		t.Error("a daemon that does not answer was reported as gone")
	}
	// The waiting call started before the immediate one, so it has been
	// running for longer than the timeout.
	select {
	case err := <-waiting:
		t.Errorf("the waiting List call ended: %v", err)
	case <-time.After(requestTimeout):
	}
}

// A List call that waits for a change must fail, not hang, when the daemon
// goes away.
func TestWaitingListFailsWhenDaemonStops(t *testing.T) {
	endpoint := temporaryEndpoint(t)
	fake, stop := startFakeDaemonAt(t, endpoint)
	fake.listArrived = make(chan struct{}, 1)
	fake.listCancelled = make(chan struct{}, 1)
	client := connect(t, endpoint)

	finished := make(chan error, 1)
	go func() {
		_, err := client.List(context.Background(), Query{}, 1)
		finished <- err
	}()

	const patience = 5 * time.Second
	select {
	case <-fake.listArrived:
	case <-time.After(patience):
		t.Fatal("the List call did not reach the daemon")
	}

	stop()
	select {
	case err := <-finished:
		if !errors.Is(err, ErrConnectionLost) {
			t.Errorf("List error = %v, want ErrConnectionLost", err)
		}
	case <-time.After(patience):
		t.Fatal("List kept waiting after the daemon stopped")
	}
}

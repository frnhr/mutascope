package daemon

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mutagen-io/mutagen/pkg/ipc"
	"github.com/mutagen-io/mutagen/pkg/mutagen"
	daemonsvc "github.com/mutagen-io/mutagen/pkg/service/daemon"
	synchronizationsvc "github.com/mutagen-io/mutagen/pkg/service/synchronization"
)

// fakeDaemon is an in-process stand-in for the Mutagen daemon. It serves the
// same gRPC services over the same IPC transport.
type fakeDaemon struct {
	synchronizationsvc.UnimplementedSynchronizationServer

	version *daemonsvc.VersionResponse
	// versionRequests counts Version calls, one per connection attempt.
	versionRequests atomic.Int64
	// failingVersions is how many of the next Version calls fail the way a
	// vanishing daemon does.
	failingVersions atomic.Int64

	lock         sync.Mutex
	listResponse *synchronizationsvc.ListResponse
	listError    error
	listRequests []*synchronizationsvc.ListRequest
	// listDeadlines counts List calls that arrived with a deadline.
	listDeadlines int

	// With waitAfterFirstList set, the first List call is answered, and later
	// ones that wait for a change wait for their cancellation, as with a
	// daemon without changes.
	waitAfterFirstList bool

	// With listArrived set, List reports each arriving call on it and then
	// waits for the call to be cancelled, as the daemon does while nothing
	// changes. listCancelled then receives one value.
	listArrived   chan struct{}
	listCancelled chan struct{}
}

// fakeVersionService is the daemon's own service. It is a separate type
// because both services define a Terminate method.
type fakeVersionService struct {
	daemonsvc.UnimplementedDaemonServer
	fake *fakeDaemon
}

func (s *fakeVersionService) Version(context.Context, *daemonsvc.VersionRequest) (*daemonsvc.VersionResponse, error) {
	s.fake.versionRequests.Add(1)
	if s.fake.failingVersions.Add(-1) >= 0 {
		return nil, status.Error(codes.Unavailable, "transport is closing")
	}
	return s.fake.version, nil
}

func (f *fakeDaemon) List(ctx context.Context, request *synchronizationsvc.ListRequest) (*synchronizationsvc.ListResponse, error) {
	if f.listArrived != nil {
		f.listArrived <- struct{}{}
		<-ctx.Done()
		f.listCancelled <- struct{}{}
		return nil, status.FromContextError(ctx.Err()).Err()
	}

	f.lock.Lock()
	f.listRequests = append(f.listRequests, request)
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		f.listDeadlines++
	}
	wait := f.waitAfterFirstList && len(f.listRequests) > 1 && request.PreviousStateIndex != 0
	response, err := f.listResponse, f.listError
	f.lock.Unlock()

	if wait {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return response, err
}

// temporaryEndpoint returns an endpoint path in a new directory. The path is
// kept short because Unix socket paths are limited to about 100 bytes, which
// t.TempDir can exceed.
func temporaryEndpoint(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "mutascope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	return filepath.Join(directory, "daemon.sock")
}

// startFakeDaemon serves a fake daemon of the Mutagen version this build
// expects and returns it with its endpoint path.
func startFakeDaemon(t *testing.T) (*fakeDaemon, string) {
	t.Helper()
	endpoint := temporaryEndpoint(t)
	fake, _ := startFakeDaemonAt(t, endpoint)
	return fake, endpoint
}

// startFakeDaemonAt serves a fake daemon at endpoint. The returned function
// stops it, as does the end of the test. configure functions prepare the fake
// before it serves, for tests in which a client is already trying to connect.
func startFakeDaemonAt(t *testing.T, endpoint string, configure ...func(*fakeDaemon)) (*fakeDaemon, func()) {
	t.Helper()
	listener, err := ipc.NewListener(endpoint)
	if err != nil {
		t.Fatal(err)
	}

	fake := &fakeDaemon{
		version: &daemonsvc.VersionResponse{
			Major: mutagen.VersionMajor,
			Minor: mutagen.VersionMinor,
			Patch: mutagen.VersionPatch,
			Tag:   mutagen.VersionTag,
		},
		listResponse: &synchronizationsvc.ListResponse{},
	}
	for _, prepare := range configure {
		prepare(fake)
	}
	server := grpc.NewServer()
	daemonsvc.RegisterDaemonServer(server, &fakeVersionService{fake: fake})
	synchronizationsvc.RegisterSynchronizationServer(server, fake)
	go func() {
		// A server that fails to serve shows as a failed connection.
		_ = server.Serve(listener)
	}()
	t.Cleanup(server.Stop)

	return fake, server.Stop
}

// connect connects to the fake daemon and closes the client with the test.
func connect(t *testing.T, endpoint string) *Client {
	t.Helper()
	client, err := Connect(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

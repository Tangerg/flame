package bootstrap

import (
	"context"
	"errors"
	"testing"

	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	frame "github.com/Tangerg/frame/sdk/go"
)

func TestBackendCanCloseDuringTheOpeningResync(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, _, _ := openProtocolRuntime(t, newReplyStub("unused"))
	client := newBackendClient(t, host)
	topics := []protocol.Topic{{Name: protocol.TopicSessions}}
	ctx, detach := context.WithCancelCause(t.Context())
	defer detach(nil)
	_, events, err := client.WatchRuntime(ctx, protocol.WatchRuntimeRequest{Topics: topics})
	if err != nil {
		t.Fatal(err)
	}
	cause := errors.New("backend detached")
	detach(cause)

	var opened int
	var closeErr error
	var failures []error
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		client.WatchRuntimeTopics(t.Context(), topics, func(event protocol.CatalogEvent) {
			if event.Resync != nil {
				opened++
			}
			closeErr = client.Close()
		}, func(err error) {
			failures = append(failures, err)
		})
	}()
	waitForSignal(t, stopped, "the backend closing from its opening resync")
	if opened != 1 || closeErr != nil || len(failures) != 1 || !errors.Is(failures[0], runtimeclient.ErrClosed) {
		t.Fatalf("opened %d times, close returned %v, watch failures %v", opened, closeErr, failures)
	}
	var stoppedBy error
	for event, err := range events {
		if err == nil {
			t.Fatalf("detached subscription delivered %+v", event)
		}
		stoppedBy = err
	}
	if !errors.Is(stoppedBy, context.Canceled) || !errors.Is(stoppedBy, cause) {
		t.Fatalf("detached subscription lost its cancellation cause: %v", stoppedBy)
	}
}

func newBackendClient(t *testing.T, host *Instance) *runtimeclient.Client {
	t.Helper()
	imports, err := protocol.RuntimeCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	transport := frame.Transport{Call: host.Endpoint().InvokeFrame}
	services := make(map[string]frame.Service, len(imports))
	for slot, capability := range imports {
		services[slot], err = transport.Bind(capability)
		if err != nil {
			t.Fatal(err)
		}
	}
	client, err := runtimeclient.NewFrame(services)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

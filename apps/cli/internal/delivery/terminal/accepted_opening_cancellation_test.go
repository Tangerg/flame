package terminal

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/core/input"
)

func TestTerminalCancelsAnAcceptedOpeningBeforeItsFirstEvent(t *testing.T) {
	finishProvider := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		if _, err := io.Copy(io.Discard, request.Body); err != nil {
			return
		}
		select {
		case <-request.Context().Done():
		case <-finishProvider:
		}
	}))
	t.Cleanup(provider.Close)
	defer close(finishProvider)
	connection, session := openTerminalIntegrationRuntime(t, provider.URL)
	observing := make(chan string, 1)
	backend := &heldOpeningEvents{Connection: connection, observing: observing}
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(connection, backend, session))
	host.Shows(t, "Ask flame")
	if !host.Type("start and cancel this run") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var runID string
	select {
	case runID = <-observing:
	case <-ctx.Done():
		t.Fatal("terminal did not receive the Run acknowledgement")
	}
	if _, pending := store().Queue().Head(session.ID); pending {
		t.Fatal("the acknowledged opening still owns an outbox entry")
	}
	changes, err := connection.Subscribe(ctx, changefeed.Subscription{Topics: []protocol.RuntimeTopic{protocol.TopicRunsChanged}})
	if err != nil {
		t.Fatal(err)
	}
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	for event, err := range changes {
		if err != nil {
			t.Fatalf("cancellation of acknowledged Run %s: %v", runID, err)
		}
		if event.Type != protocol.RuntimeResync && !slices.Contains(event.RunIDs, runID) {
			continue
		}
		run, err := connection.GetRun(ctx, runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == protocol.RunStatusFinished {
			if run.Outcome.Status != protocol.OutcomeCanceled {
				t.Fatalf("acknowledged Run finished with %+v", run.Outcome)
			}
			return
		}
	}
	t.Fatalf("cancellation of acknowledged Run %s produced no terminal event", runID)
}

type heldOpeningEvents struct {
	*runtimebinding.Connection
	observing chan<- string
}

func (r *heldOpeningEvents) StartRun(ctx context.Context, request authoring.StartRun) (conversation.SegmentStream, error) {
	stream, err := r.Connection.StartRun(ctx, request)
	if err != nil {
		return conversation.SegmentStream{}, err
	}
	runID := stream.RunID
	stream.Events = func(func(conversation.RunEvent, error) bool) {
		r.observing <- runID
		<-ctx.Done()
	}
	return stream, nil
}

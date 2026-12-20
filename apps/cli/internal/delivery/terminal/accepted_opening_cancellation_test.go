package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/apps/cli/internal/runtimefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/uitest"
)

func TestTerminalCancelsAnAcceptedOpeningBeforeItsFirstEvent(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(runtimefixture.ServeDelegatedApproval))
	t.Cleanup(provider.Close)
	connection, session := openTerminalIntegrationRuntime(t, provider.URL)
	reviewedPolicy, policyErr := connection.GetApprovalMode(t.Context())
	if policyErr != nil {
		t.Fatal(policyErr)
	}
	if _, err := connection.SetApprovalMode(t.Context(), protocol.SetApprovalModeRequest{Mode: protocol.ApprovalModeSafe, Version: reviewedPolicy.Version}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, changefeed.Subscription{Topics: []protocol.RuntimeTopic{protocol.TopicRunsChanged}})
	if err != nil {
		t.Fatal(err)
	}
	host, runID := startUnobservedTerminalRun(t, connection, session, runtimefixture.ChildApprovalProbe, nil)
	for _, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		run, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if run.Run.Status == protocol.RunStatusWaiting {
			if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
				t.Fatal("terminal refused the cancel key")
			}
			host.Shows(t, "canceled")
			finished, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: runID})
			if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Canceled {
				t.Fatalf("acknowledged Run after cancellation = %+v, %v", finished, err)
			}
			return
		}
	}
	t.Fatalf("acknowledged Run %s did not reach approval: %v", runID, context.Cause(ctx))
}

func TestTerminalKeepsCancellationWhenTheModelReplyIsAbandoned(t *testing.T) {
	provider, dispatched := runtimefixture.HoldModelCall(t)
	connection, session := openTerminalIntegrationRuntime(t, provider)
	releaseSnapshot := make(chan struct{})
	host, runID := startUnobservedTerminalRun(t, connection, session, "cancel the in-flight model call", releaseSnapshot)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case <-dispatched:
	case <-ctx.Done():
		t.Fatal("model provider did not receive the Run request")
	}
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	host.Shows(t, "canceled")
	run, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: runID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Canceled || run.Run.Outcome.LossReason != "" {
		t.Fatalf("dispatched Run after cancellation = %+v, %v", run, err)
	}
	close(releaseSnapshot)
	host.Shows(t, "canceled")
}

func startUnobservedTerminalRun(t *testing.T, connection *runtimebinding.Connection, session conversation.Session, prompt string, releaseSnapshot <-chan struct{}) (*uitest.Host, string) {
	t.Helper()
	observing := make(chan string, 1)
	backend := &heldOpeningEvents{Connection: connection, observing: observing, releaseSnapshot: releaseSnapshot}
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(backend, session))
	host.Shows(t, "Ask flame")
	if !host.Type(prompt) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case runID := <-observing:
		if _, pending := store().Queue().Head(session.ID); pending {
			t.Fatal("the acknowledged opening still owns an outbox entry")
		}
		return host, runID
	case <-ctx.Done():
		t.Fatal("terminal did not receive the Run acknowledgement")
		return nil, ""
	}
}

type heldOpeningEvents struct {
	*runtimebinding.Connection
	observing       chan<- string
	releaseSnapshot <-chan struct{}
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

func (r *heldOpeningEvents) GetSession(ctx context.Context, id string) (conversation.SessionSnapshot, error) {
	snapshot, err := r.Connection.GetSession(ctx, id)
	if err == nil && r.releaseSnapshot != nil {
		if latest, ok := snapshot.LatestRun(); ok && latest.Status == protocol.RunStatusFinished {
			select {
			case <-r.releaseSnapshot:
			case <-ctx.Done():
				return conversation.SessionSnapshot{}, context.Cause(ctx)
			}
		}
	}
	return snapshot, err
}

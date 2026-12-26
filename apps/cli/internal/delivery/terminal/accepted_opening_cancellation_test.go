package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/runtimebinding"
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
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicRuns}}})
	if err != nil {
		t.Fatal(err)
	}
	host, runID := startUnobservedTerminalRun(t, connection, session, runtimefixture.ChildApprovalProbe)
	for _, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		run, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if run.Run.Status == protocol.RunStatusWaiting {
			cancelUnobservedTerminalRun(t, ctx, host, connection, session.Key(), runID)
			return
		}
	}
	t.Fatalf("acknowledged Run %s did not reach approval: %v", runID, context.Cause(ctx))
}

func TestTerminalCancelsAnInFlightModelCallBeforeItsFirstEvent(t *testing.T) {
	provider, dispatched := runtimefixture.HoldModelCall(t)
	connection, session := openTerminalIntegrationRuntime(t, provider)
	host, runID := startUnobservedTerminalRun(t, connection, session, "cancel the in-flight model call")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case <-dispatched:
	case <-ctx.Done():
		t.Fatal("model provider did not receive the Run request")
	}
	cancelUnobservedTerminalRun(t, ctx, host, connection, session.Key(), runID)
}

func delayTerminalCancellation(t *testing.T, provider string, readSnapshot <-chan struct{}) (*runtimebinding.Connection, conversation.Session, <-chan struct{}, func()) {
	t.Helper()
	cancelSent, forward := make(chan struct{}), make(chan struct{})
	connection, session := openTerminalThrough(t, provider, func(endpoint string) string {
		target, err := url.Parse(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		proxy := httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
		sent := sync.OnceFunc(func() { close(cancelSent) })
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			var wait <-chan struct{}
			switch req.Header.Get("X-Method") {
			case "runs.cancel":
				sent()
				wait = forward
			case "sessions.snapshot":
				select {
				case <-cancelSent:
					wait = readSnapshot
				default:
				}
			}
			if wait != nil {
				select {
				case <-wait:
				case <-req.Context().Done():
					return
				}
			}
			proxy.ServeHTTP(w, req)
		}))
		t.Cleanup(server.Close)
		t.Cleanup(server.CloseClientConnections)
		return server.URL
	})
	awaitProviderProgram(t, connection)
	release := sync.OnceFunc(func() { close(forward) })
	t.Cleanup(release)
	return connection, session, cancelSent, release
}

func TestTerminalShowsCompletionWhenItWinsAfterTheCancelPreflight(t *testing.T) {
	provider, finish := runtimefixture.PausedInteractiveModel(t)
	readSnapshot := make(chan struct{})
	connection, session, cancelSent, forward := delayTerminalCancellation(t, provider, readSnapshot)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	changes, err := connection.Subscribe(ctx, protocol.WatchRuntimeRequest{Topics: []protocol.Topic{{Name: protocol.TopicRuns, SessionID: session.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	host, runID := startUnobservedTerminalRun(t, connection, session, "finish this turn")
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	select {
	case <-cancelSent:
	case <-ctx.Done():
		t.Fatal("cancellation did not leave the terminal")
	}
	finish()
	for _, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		detail, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: runID})
		if err != nil {
			t.Fatal(err)
		}
		if detail.Run.Outcome == nil {
			continue
		}
		if detail.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("expected natural completion before forwarding cancellation, got %+v", detail.Run.Outcome)
		}
		forward()
		close(readSnapshot)
		host.Shows(t, "input received")
		host.Shows(t, "completed")
		host.Shows(t, "tab read")
		host.Hides(t, "Canceled")
		return
	}
	t.Fatal("missing completion before cancellation")
}

func TestTerminalAcceptsTheNextTurnWhenTheWatchFinishesBeforeTheStopReply(t *testing.T) {
	resume := make(chan struct{})
	provider := httptest.NewServer(runtimefixture.StreamReply(t, resume))
	t.Cleanup(provider.Close)
	connection, session, cancelSent, forward := delayTerminalCancellation(t, provider.URL, nil)
	release := make(chan struct{})
	finish := sync.OnceFunc(func() { close(release) })
	defer finish()
	host := openSessionNavigationTerminal(t, &deferredWatchClose{connection, release}, session)
	if !host.Type("describe the changes") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the first turn")
	}
	host.Shows(t, "Inspecting")
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	select {
	case <-cancelSent:
	case <-time.After(10 * time.Second):
		t.Fatal("cancellation did not leave the terminal")
	}
	close(resume)
	host.Shows(t, "All clear")
	// The terminal frame owns completion even while closing the watch is
	// blocked. No cleanup callback should need to announce that outcome.
	host.Shows(t, "completed")
	host.Hides(t, "tab read")
	host.Hides(t, "ctrl+c stop")
	finish()
	host.Shows(t, "tab read")
	if !host.Type("trace a long investigation") || !host.Press(input.Enter) {
		t.Fatal("the stop blocked the next turn after completion")
	}
	host.Shows(t, "Reviewing the previous result")
	forward()
	host.Shows(t, "tab read")
	host.Hides(t, "Canceled")
}

type deferredWatchClose struct {
	*runtimebinding.Connection
	release <-chan struct{}
}

func (r *deferredWatchClose) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	watch, err := r.Connection.ObserveSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, err
	}
	updates := watch.Updates
	watch.Updates = func(yield func(conversation.SessionUpdate, error) bool) {
		updates(yield)
		<-r.release
	}
	return watch, nil
}

func cancelUnobservedTerminalRun(t *testing.T, ctx context.Context, host *uitest.Host, connection *runtimebinding.Connection, key protocol.SessionKey, runID string) {
	t.Helper()
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	host.Shows(t, "Canceled")
	host.Shows(t, "tab read")
	run, err := connection.GetRun(ctx, protocol.GetRunRequest{SessionKey: key, RunID: runID})
	if err != nil || run.Run.Status != protocol.RunStatusFinished || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Canceled || run.Run.Outcome.LossReason != "" {
		t.Fatalf("acknowledged Run after cancellation = %+v, %v", run, err)
	}
}

func startUnobservedTerminalRun(t *testing.T, connection *runtimebinding.Connection, session conversation.Session, prompt string) (*uitest.Host, string) {
	t.Helper()
	observing := make(chan string, 1)
	backend := &heldOpeningEvents{Connection: connection, observing: observing}
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(backend, session))
	host.Shows(t, "Ask flame")
	if !host.Type(prompt) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case runID := <-observing:
		if store().Queue().Sending(session.ID) {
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
	observing chan<- string
}

func (r *heldOpeningEvents) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	session, err := r.Connection.GetSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, err
	}
	root, ok := session.ActiveRun()
	if !ok {
		return conversation.Observation{}, conversation.ErrNotFound
	}
	select {
	case r.observing <- root.ID:
	case <-ctx.Done():
		return conversation.Observation{}, context.Cause(ctx)
	}
	<-ctx.Done()
	return conversation.Observation{}, context.Cause(ctx)
}

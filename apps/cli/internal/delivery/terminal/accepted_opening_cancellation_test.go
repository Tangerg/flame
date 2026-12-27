package terminal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync"
	"sync/atomic"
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

func delayTerminalCancellation(t *testing.T, provider string) (*runtimebinding.Connection, conversation.Session, <-chan int32, func()) {
	t.Helper()
	cancelSent, forward := make(chan int32, 1), make(chan struct{})
	connection, session := openTerminalThrough(t, provider, func(endpoint string) string {
		target, err := url.Parse(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		proxy := httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) { request.SetURL(target) }}
		var reads atomic.Int32
		sent := sync.OnceFunc(func() { cancelSent <- reads.Load() })
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.Header.Get("X-Method") {
			case "runs.get":
				reads.Add(1)
			case "runs.cancel":
				sent()
				select {
				case <-forward:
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
	connection, session, cancelSent, forward := delayTerminalCancellation(t, provider)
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
	case reads := <-cancelSent:
		if reads != 1 {
			t.Errorf("an opening without a Run view needed one condition lookup, got %d", reads)
		}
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
		host.Shows(t, "input received")
		host.Shows(t, "completed")
		host.Shows(t, "tab read")
		host.Hides(t, "Canceled")
		return
	}
	t.Fatal("missing completion before cancellation")
}

func TestTerminalAcceptsTheNextTurnWhenCompletionPrecedesTheStopReply(t *testing.T) {
	resume := make(chan struct{})
	provider := httptest.NewServer(runtimefixture.StreamReply(t, resume))
	t.Cleanup(provider.Close)
	connection, session, cancelSent, forward := delayTerminalCancellation(t, provider.URL)
	host := openSessionNavigationTerminal(t, connection, session)
	if !host.Type("describe the changes") || !host.Press(input.Enter) {
		t.Fatal("terminal refused the first turn")
	}
	host.Shows(t, "Inspecting")
	if !host.Send(input.Key{Code: input.Character, Rune: 'c', Mods: input.Ctrl}) {
		t.Fatal("terminal refused the cancel key")
	}
	select {
	case reads := <-cancelSent:
		if reads != 0 {
			t.Errorf("stopping the displayed Run made %d extra reads", reads)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cancellation did not leave the terminal")
	}
	close(resume)
	host.Shows(t, "All clear")
	// The watch owns completion even while the stop command is blocked.
	host.Shows(t, "completed")
	host.Shows(t, "tab read")
	host.Hides(t, "ctrl+c stop")
	if !host.Type("trace a long investigation") || !host.Press(input.Enter) {
		t.Fatal("the stop blocked the next turn after completion")
	}
	host.Shows(t, "Reviewing the previous result")
	forward()
	host.Shows(t, "tab read")
	host.Hides(t, "Canceled")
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
	backend := &heldOpeningEvents{Connection: connection, observing: observing, stopped: make(chan struct{})}
	host, _, store := runUIFromConfig(t, sessionNavigationConfig(backend, session))
	host.Shows(t, "Ask flame")
	if !host.Type(prompt) || !host.Press(input.Enter) {
		t.Fatal("terminal refused the prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	select {
	case runID := <-observing:
		waitForTerminalState(t, ctx, "retirement of the acknowledged opening", func() (bool, error) {
			return !store().Queue().Sending(session.ID), nil
		})
		return host, runID
	case <-ctx.Done():
		t.Fatal("terminal did not receive the Run acknowledgement")
		return nil, ""
	}
}

type heldOpeningEvents struct {
	*runtimebinding.Connection
	observing chan<- string
	stopped   chan struct{}
}

func (r *heldOpeningEvents) CancelRun(ctx context.Context, request protocol.CancelRunRequest) (protocol.Cancellation, error) {
	receipt, err := r.Connection.CancelRun(ctx, request)
	close(r.stopped)
	return receipt, err
}

// Hold the first Run change until the terminal has had to use its receipt
// as the cancellation target. Then let the same stream report the outcome.
func (r *heldOpeningEvents) ObserveSession(ctx context.Context, id string) (conversation.Observation, error) {
	watch, err := r.Connection.ObserveSession(ctx, id)
	if err != nil {
		return conversation.Observation{}, err
	}
	updates := watch.Updates
	initial := watch.Snapshot
	watch.Updates = func(yield func(conversation.SessionEvent, error) bool) {
		held := false
		for event, err := range updates {
			if !held && event.Change != nil {
				initial, err = event.Change(initial)
				if err != nil {
					yield(conversation.SessionEvent{}, err)
					return
				}
				if root, ok := initial.ActiveRun(); ok {
					held = true
					select {
					case r.observing <- root.ID:
					case <-ctx.Done():
						return
					}
					select {
					case <-r.stopped:
					case <-ctx.Done():
						return
					}
				}
			}
			if !yield(event, err) {
				return
			}
		}
	}
	return watch, nil
}

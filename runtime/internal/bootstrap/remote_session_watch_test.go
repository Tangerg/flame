package bootstrap

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
	runtimeclient "github.com/Tangerg/flame/sdk/go/client"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
)

func observeRemote(t *testing.T, ctx context.Context, client *runtimeclient.Client, id string) *sessionObservation {
	t.Helper()
	watching, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	start, events, err := client.WatchSession(watching, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}, Previews: new(false)})
	if err != nil || start.View == nil {
		t.Fatalf("attach to session: %+v,%v", start, err)
	}
	return &sessionObservation{view: start.View, changes: events, cancel: cancel}
}

func TestRemoteRunOpeningRedeliversOnlyTheOriginalReceipt(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	model := newLifecycleModel()
	close(model.releaseFirstCall)
	close(model.releaseResumedCall)
	host, api, _ := openProtocolRuntime(t, model)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	client := connectRunObserver(t, host, discovery.ServerInfo)
	options := protocol.CommandOptions{
		IdempotencyNamespace: discovery.Scope,
		IdempotencyKey:       "opening-receipt-session",
	}
	session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
	if err != nil {
		t.Fatal(err)
	}
	start := protocol.StartRunRequest{
		Target: existingTarget(session),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "ask one question"}},
	}
	options.IdempotencyKey = "original-start-receipt"
	original := observeRemote(t, ctx, client, session.ID)
	started, err := client.StartRun(ctx, start, options)
	if err != nil {
		t.Fatal(err)
	}
	original.rootID = started.RunID
	awaitBoundary(t, original, "original Start")
	startReceipt, err := client.StartRun(ctx, start, options)
	if err != nil || !reflect.DeepEqual(startReceipt, started) {
		t.Fatalf("Start redelivery changed its receipt: %+v, %v", startReceipt, err)
	}

	pending, err := client.ListRequests(ctx, protocol.ListRequestsRequest{RootRunID: started.RunID})
	if err != nil || len(pending.Data) != 1 {
		t.Fatalf("parked question = %+v, %v", pending, err)
	}
	resume := replyTo(pending.Data[0], "Yes")
	resume.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: "continue with this context"}}
	original = observeRemote(t, ctx, client, session.ID)
	original.rootID = started.RunID
	options.IdempotencyKey = "original-resume-receipt"
	resumed, err := client.RespondRun(ctx, resume, options)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, original, "original Resume")
	resumeReceipt, err := client.RespondRun(ctx, resume, options)
	if err != nil || !reflect.DeepEqual(resumeReceipt, resumed) {
		t.Fatalf("Resume redelivery changed its receipt: %+v, %v", resumeReceipt, err)
	}
	finished, err := client.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed || model.calls.Load() != 2 {
		t.Fatalf("Run after redelivery = %+v, model calls = %d, error = %v", finished, model.calls.Load(), err)
	}
}

func TestRemoteSessionStreamDropsBufferedEventsWhenObservationStops(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newReplyStub("completed before observation"))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	detached := errors.New("observer detached")
	for _, test := range []struct {
		name  string
		kind  error
		cause error
	}{
		{name: "client-close", kind: runtimeclient.ErrClosed},
		{name: "observer-cancel", kind: context.Canceled, cause: detached},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := connectRunObserver(t, host, discovery.ServerInfo)
			options := protocol.CommandOptions{
				IdempotencyNamespace: discovery.Scope,
				IdempotencyKey:       fixtureCommandKey(test.name + "-session"),
			}
			session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
			if err != nil {
				t.Fatal(err)
			}
			observer, detach := context.WithCancelCause(ctx)
			defer detach(nil)
			options.IdempotencyKey = fixtureCommandKey(test.name + "-start")
			watch := observeRemote(t, observer, client, session.ID)
			started, err := client.StartRun(ctx, protocol.StartRunRequest{
				Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "produce one reply"}},
			}, options)
			if err != nil {
				t.Fatal(err)
			}
			waitForProtocolRunTerminal(t, ctx, api, started.RunID)
			if test.cause != nil {
				detach(test.cause)
			} else if err := client.Close(); err != nil {
				t.Fatal(err)
			}
			var observationErr error
			for event, err := range watch.changes {
				if err == nil {
					t.Fatalf("stopped observer delivered buffered session event: %+v", event)
				}
				observationErr = err
			}
			if !errors.Is(observationErr, test.kind) || test.cause != nil && !errors.Is(observationErr, test.cause) {
				t.Fatalf("stopped observer returned %v, want %v and %v", observationErr, test.kind, test.cause)
			}
			run, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
			if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("durable root Run = %+v, error = %v", run, err)
			}
		})
	}
}

func TestRemoteSessionWatchRejectsMisroutedChanges(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newReplyStub("completed"))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		want   error
		damage func(string, string) string
	}{
		{"wrong-session", protocol.ErrInvalidResponse, func(frame, id string) string { return strings.ReplaceAll(frame, id, "ses_different") }},
		{"gap", runtimeclient.ErrSessionGap, func(frame, _ string) string { return strings.Replace(frame, `"previous":"`, `"previous":"wrong-`, 1) }},
		{"inherited-cursor", protocol.ErrInvalidResponse, func(frame, _ string) string {
			prefix, data, ok := strings.Cut(frame, "id: ")
			id, rest, found := strings.Cut(data, "\n")
			if !ok || !found {
				return frame
			}
			return "id: " + id + "\n\n" + prefix + rest
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}})
			if err != nil {
				t.Fatal(err)
			}
			client := connectSessionObserver(t, host, discovery.ServerInfo, 0, func(frame string) string {
				if strings.Contains(frame, `"session.change"`) {
					return test.damage(frame, created.ID)
				}
				return frame
			})
			observed := observeRemote(t, ctx, client, created.ID)
			started, err := client.StartRun(ctx, protocol.StartRunRequest{Target: existingTarget(created), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "reply"}}}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: fixtureCommandKey(test.name + "-start")})
			if err != nil {
				t.Fatal(err)
			}
			var rejected bool
			for event, err := range observed.changes {
				if event != (protocol.SessionEvent{}) || !errors.Is(err, test.want) {
					t.Fatalf("watch returned %+v, %v, want only %v", event, err, test.want)
				}
				rejected = true
			}
			if !rejected {
				t.Fatal("observer did not report a damaged change")
			}
			finished := waitForProtocolRunTerminal(t, ctx, api, started.RunID)
			if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("invalidating the observer changed the run: %+v", finished.Run)
			}
		})
	}
}

func TestRemoteSessionMessageLimitAppliesToTheJSONEnvelope(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newReplyStub("completed"))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	const limit = 16 << 10
	for _, test := range []struct {
		name string
		size int
	}{
		{"at-limit", limit}, {"over-limit", limit + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := connectSessionObserver(t, host, discovery.ServerInfo, limit, func(body string) string {
				prefix, data, found := strings.Cut(body, "data: ")
				envelope, tail, complete := strings.Cut(data, "\n")
				if !found || !complete || len(envelope) > test.size {
					t.Error("unexpected watch acknowledgement")
					return body
				}
				return prefix + "data: " + envelope + strings.Repeat(" ", test.size-len(envelope)) + "\n" + tail
			})
			options := protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: fixtureCommandKey(test.name + "-session")}
			session, err := client.CreateSession(ctx, protocol.CreateSessionRequest{}, options)
			if err != nil {
				t.Fatal(err)
			}
			watchCtx, stop := context.WithCancel(ctx)
			defer stop()
			watch, _, err := client.WatchSession(watchCtx, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID}})
			if test.size > limit {
				if !errors.Is(err, protocol.ErrInvalidResponse) {
					t.Fatalf("oversized acknowledgement: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if watch.View == nil || watch.View.Info.ID != session.ID {
				t.Fatalf("watch acknowledged another session: %+v", watch)
			}
		})
	}
}

func connectSessionObserver(t *testing.T, host *Instance, info protocol.ServerInfo, limit int, transform func(string) string) *runtimeclient.Client {
	t.Helper()
	const token = "run-stream-test-token"
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: host.Endpoint(), PluginControl: host.PluginControl(),
		Addr: "127.0.0.1:0", ServerInfo: info, LocalToken: token,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	handler := server.Handler()
	methodHeader := runtimehttp.Contract().Headers.Method
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(methodHeader) == delivery.SessionsWatch.String() {
			w = &changedSessionFrame{ResponseWriter: w, transform: transform}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(remote.Close)

	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{Endpoint: remote.URL, Token: token, MaxMessageBytes: limit})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return client
}

type changedSessionFrame struct {
	http.ResponseWriter
	transform func(string) string
}

func (w *changedSessionFrame) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *changedSessionFrame) Write(data []byte) (int, error) {
	if _, err := w.ResponseWriter.Write([]byte(w.transform(string(data)))); err != nil {
		return 0, err
	}
	return len(data), nil
}

func TestRemoteSessionWatchAppliesEachBatchOnce(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newReplyStub("completed"))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	discovery, err := api.query[*protocol.DiscoverResponse](ctx, "runtime.describe", struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	client := connectSessionObserver(t, host, discovery.ServerInfo, 0, func(frame string) string {
		if strings.Contains(frame, `"session.change"`) {
			return frame + frame
		}
		return frame
	})
	created, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original"}})
	if err != nil {
		t.Fatal(err)
	}
	watch := observeRemote(t, ctx, client, created.ID)
	next, stop := iter.Pull2(watch.changes)
	defer stop()
	cursor := watch.view.Cursor
	version := created.Version
	for _, title := range []string{"First", "Second"} {
		updated, err := client.UpdateSession(ctx, protocol.UpdateSessionRequest{SessionID: created.ID, Version: version, Title: &title}, protocol.CommandOptions{IdempotencyNamespace: discovery.Scope, IdempotencyKey: fixtureCommandKey("watch-" + title)})
		if err != nil {
			t.Fatal(err)
		}
		event, err, ok := next()
		change := event.Change
		if !ok || err != nil || change == nil || change.Previous != cursor || change.Info == nil || change.Info.Title != title || change.Info.Version != updated.Version {
			t.Fatalf("wanted committed rename to %q after %s, got %+v, %v", title, cursor, change, err)
		}
		cursor, version = change.Cursor, updated.Version
	}
}

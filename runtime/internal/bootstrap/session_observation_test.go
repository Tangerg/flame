package bootstrap

import (
	"context"
	"crypto/rand"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Commands must cross the same admission boundary as native and remote clients.
type protocolFixture struct {
	host *Instance
}

func (f *protocolFixture) command[T any](ctx context.Context, method delivery.Name, input any) (T, error) {
	return f.host.Endpoint().Call[any, T](ctx, method, input, protocol.CommandOptions{IdempotencyKey: rand.Text()})
}

func (f *protocolFixture) query[T any](ctx context.Context, method delivery.Name, input any) (T, error) {
	return f.host.Endpoint().Call[any, T](ctx, method, input, protocol.CommandOptions{})
}

func (f *protocolFixture) subscribe[T, Event any](ctx context.Context, method delivery.Name, input any) (T, iter.Seq2[Event, error], error) {
	result := f.host.Endpoint().Invoke(ctx, method, input, protocol.CommandOptions{})
	return result.Stream[T, Event](method.String())
}

// modelCalls reads what Runtime recorded about the model calls of a Run, in the
// order they started.
func (f *protocolFixture) modelCalls(t *testing.T, key protocol.SessionKey, runID string) []protocol.ModelCall {
	t.Helper()
	request := protocol.ListTrajectoryRequest{SessionKey: key, RunID: runID, Kind: "modelCall"}
	var calls []protocol.ModelCall
	for {
		page, err := f.query[*protocol.Page[protocol.Trace]](t.Context(), delivery.TrajectoryList, request)
		if err != nil {
			t.Fatal(err)
		}
		for _, trace := range page.Data {
			call, err := f.query[*protocol.ModelCall](t.Context(), delivery.ModelCallsGet, protocol.GetModelCallRequest{SessionKey: key, CallID: trace.CallID})
			if err != nil {
				t.Fatal(err)
			}
			calls = append(calls, *call)
		}
		if page.NextCursor == "" {
			return calls
		}
		request.Cursor = page.NextCursor
	}
}

type sessionObservation struct {
	view    *protocol.SessionView
	changes iter.Seq2[protocol.SessionEvent, error]
	cancel  context.CancelFunc
	rootID  string
}

func (f *protocolFixture) observe(ctx context.Context, id string) (*sessionObservation, error) {
	observed, cancel := context.WithCancel(ctx)
	view, changes, err := f.subscribe[*protocol.SessionView, protocol.SessionEvent](observed, "sessions.watch", protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: id}, Previews: new(false)})
	if err != nil {
		cancel()
		return nil, err
	}
	return &sessionObservation{view: view, changes: changes, cancel: cancel}, nil
}

func observeBefore(t *testing.T, ctx context.Context, api *protocolFixture, id string) *sessionObservation {
	t.Helper()
	watch, err := api.observe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(watch.cancel)
	return watch
}

func existingTarget(info *protocol.SessionInfo) protocol.StartTarget {
	return protocol.StartTarget{Kind: protocol.StartExisting, SessionID: info.ID, HistoryID: info.HistoryID, Condition: info.Current.Start.Condition}
}

func (f *protocolFixture) startObserved(ctx context.Context, id string, input []protocol.InputBlock, options *protocol.RunOptions) (*protocol.Started, *sessionObservation, error) {
	observation, err := f.observe(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !observation.view.Info.Current.Start.Allowed() {
		observation.cancel()
		return nil, nil, fmt.Errorf("session does not permit opening: %s", observation.view.Info.Current.Start.Reason)
	}
	request := protocol.StartRunRequest{Target: existingTarget(&observation.view.Info), Input: input, Options: options}

	started, err := f.host.Endpoint().Call[protocol.StartRunRequest, *protocol.Started](ctx, delivery.RunsStart, request, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		observation.cancel()
		return nil, nil, err
	}
	observation.rootID = started.RunID
	return started, observation, nil
}

func (f *protocolFixture) respondObserved(ctx context.Context, request protocol.RespondRunRequest) (*protocol.Responded, *sessionObservation, error) {
	observation, err := f.observe(ctx, request.SessionID)
	if err != nil {
		return nil, nil, err
	}

	resumed, err := f.host.Endpoint().Call[protocol.RespondRunRequest, *protocol.Responded](ctx, delivery.RunsRespond, request, protocol.CommandOptions{IdempotencyKey: rand.Text()})
	if err != nil {
		observation.cancel()
		return nil, nil, err
	}
	observation.rootID = request.RootRunID
	return resumed, observation, nil
}

func awaitBoundary(t *testing.T, window *sessionObservation, phase string) *protocol.SessionView {
	t.Helper()
	defer window.cancel()
	timer := time.AfterFunc(lifecycleWaitBudget(t), window.cancel)
	defer timer.Stop()
	view := *window.view
	for event, err := range window.changes {
		if err != nil {
			t.Fatalf("%s: %v", phase, err)
		}
		if event.Reset != nil {
			t.Fatalf("%s: session reset: %v", phase, event.Reset)
		}
		change := event.Change
		if change == nil {
			continue
		}
		view, err = view.Apply(*change)
		if err != nil {
			t.Fatalf("%s: invalid session change: %v", phase, err)
		}
		if root := shownRun(&view, window.rootID); root != nil && root.Status != protocol.RunStatusRunning {
			return &view
		}
	}
	t.Fatalf("%s: session observation ended before run %s reached a decision or finished", phase, window.rootID)
	return nil
}

func shownRun(view *protocol.SessionView, id string) *protocol.Run {
	for _, run := range view.Items.Runs {
		if run.ID == id {
			return &run
		}
	}
	return nil
}

func TestNativeSessionObservationPreservesCancellationCause(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	host, api, _ := openProtocolRuntime(t, newLifecycleModel())
	deadline, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	ctx, cancel := context.WithCancelCause(deadline)
	defer cancel(nil)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	watch := host.Endpoint().Invoke(ctx, delivery.SessionsWatch, protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID}}, protocol.CommandOptions{})
	view, events, err := watch.Stream[*protocol.SessionView, protocol.SessionEvent](delivery.SessionsWatch.String())
	if err != nil {
		t.Fatal(err)
	}
	request := protocol.StartRunRequest{Target: existingTarget(&view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "hold while the observer detaches"}}}
	started, err := host.Endpoint().Call[protocol.StartRunRequest, *protocol.Started](deadline, delivery.RunsStart, request, protocol.CommandOptions{IdempotencyKey: "detach-original-run-observer"})
	if err != nil {
		t.Fatal(err)
	}
	detached := errors.New("session observer detached")
	var observationErr error
	for event, err := range events {
		if err != nil {
			observationErr = err
			break
		}
		if context.Cause(ctx) == detached {
			t.Errorf("detached observer received %+v", event)
		}
		cancel(detached)
	}
	if !errors.Is(observationErr, context.Canceled) || !errors.Is(observationErr, detached) || errors.Is(observationErr, protocol.ErrInternal) {
		t.Fatalf("session observation returned %v", observationErr)
	}
	run, err := api.query[*protocol.RunDetail](deadline, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Status != protocol.RunStatusRunning {
		t.Fatalf("run after detaching = %+v, %v", run, err)
	}
}

func recordedCommand[T any](t *testing.T, ctx context.Context, endpoint *delivery.Endpoint, method delivery.Name, key string) T {
	t.Helper()
	lookup, err := endpoint.Call[protocol.GetCommandRequest, *protocol.CommandLookup](ctx, delivery.CommandsGet, protocol.GetCommandRequest{Key: key}, protocol.CommandOptions{})
	if err != nil || lookup.State != "accepted" || lookup.Receipt == nil || lookup.Receipt.Method != method.String() || lookup.Receipt.Key != key || lookup.Decision == nil {
		t.Fatalf("command %s = %+v, %v; want an accepted %s", key, lookup, err, method)
	}
	var value T
	if err := json.Unmarshal(lookup.Decision.Value, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestSessionObserversKeepTheirOwnWindowWhenOneFallsBehind(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	_, api, _ := openProtocolRuntime(t, newReplyStub("completed"))
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	created, err := api.command[*protocol.SessionInfo](ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Original"}})
	if err != nil {
		t.Fatal(err)
	}
	_, run, err := api.startObserved(ctx, created.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Say hello"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	finished := awaitBoundary(t, run, "prepare history")
	if len(finished.Items.Data) < 2 {
		t.Fatalf("items = %d, want the opening and its reply", len(finished.Items.Data))
	}
	watch := func(limit *int) func() *protocol.ViewChange {
		t.Helper()
		_, events, err := api.subscribe[*protocol.SessionView, protocol.SessionEvent](ctx, delivery.SessionsWatch, protocol.WatchSessionRequest{
			GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: created.ID, ItemLimit: limit}, Previews: new(false),
		})
		if err != nil {
			t.Fatal(err)
		}
		next, stop := iter.Pull2(events)
		t.Cleanup(stop)
		return func() *protocol.ViewChange {
			t.Helper()
			event, err, ok := next()
			if !ok || err != nil || event.Change == nil {
				t.Errorf("session observation missed a change: %+v, %v", event, err)
				return nil
			}
			return event.Change
		}
	}
	limit := 1
	first, second, delayed := watch(nil), watch(nil), watch(&limit)
	limit = 0 // The caller no longer needs the opening request.
	version := finished.Info.Version
	for _, title := range []string{"First", "Latest"} {
		updated, err := api.command[*protocol.Session](ctx, delivery.SessionsUpdate, protocol.UpdateSessionRequest{SessionID: created.ID, Version: version, Title: &title})
		if err != nil {
			t.Fatal(err)
		}
		version = updated.Version
		var pair sync.WaitGroup
		var left, right *protocol.ViewChange
		pair.Go(func() { left = first() })
		pair.Go(func() { right = second() })
		pair.Wait()
		if left == nil || right == nil || !reflect.DeepEqual(left, right) || left.Info.Version != version || len(left.Items)+len(left.Runs)+len(left.Inputs)+len(left.Requests) != 0 {
			t.Fatalf("observers disagree after %q", title)
		}
		left.Info.Title = "local draft"
		if right.Info.Title != title {
			t.Fatal("one observer mutated another observer's result")
		}
	}
	if slow := delayed(); slow == nil || slow.Info.Title != "Latest" || slow.Info.Version != version || len(slow.Items) != 0 {
		t.Fatalf("delayed observer did not receive the latest state at once: %+v", slow)
	}
	_, next, err := api.startObserved(ctx, created.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Say goodbye"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	current := awaitBoundary(t, next, "new turn while the observer is away")
	added := len(current.Items.Data) - len(finished.Items.Data)
	if slow := delayed(); slow == nil || added < 2 || !reflect.DeepEqual(slow.Items, current.Items.Data[:added]) {
		t.Fatal("one-item watch did not receive the entire new turn in one change")
	}
}

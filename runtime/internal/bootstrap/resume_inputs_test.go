package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestQueuedUserInputsReachTheRootModelAfterRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	const task = "ask three questions in sequence"
	const questions = 3
	const steer = "root guidance while the child was working"
	const lateSteer = "root guidance while the root model call is in flight"
	inputs := []string{"extra context from first answer", "extra context from second answer"}
	expectedInputs := []string{steer, inputs[0], inputs[1], lateSteer}
	childEntered := make(chan struct{}, 1)
	releaseChild := make(chan struct{})
	dispatched := make(chan struct{}, 1)
	releaseDispatch := make(chan struct{})
	model := queuedInputsScript{
		task: task, questions: questions, expectedInputs: expectedInputs,
		childEntered: childEntered, releaseChild: releaseChild,
		dispatched: dispatched, releaseDispatch: releaseDispatch,
	}
	ctx := t.Context()
	open := func() (*Instance, *protocolFixture) {
		stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
		if err != nil {
			t.Fatal(err)
		}
		return buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, model))
	}
	host, api := open()
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "Consecutive questions",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Delegate the questions."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForSignal(t, childEntered, "the child model call")
	options := runCommandOptions(host.Endpoint(), fixtureCommandKey("pending-root-steer"))
	steerCommand := steerRequest(t, ctx, api, session.Key(), started.RunID, []protocol.InputBlock{{Kind: protocol.InputText, Text: steer}})
	steered := host.Endpoint().Invoke(ctx, delivery.RunsSteer, steerCommand, options)
	if steered.Failure != nil {
		t.Fatal(steered.Failure)
	}
	steerItemID := steered.Value.(*protocol.Delivery).UserItemID
	close(releaseChild)
	awaitBoundary(t, events, "first question")

	for index := range questions {
		if index == questions-1 {
			pendingSnapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{
				SessionID: session.ID, ItemReadWindow: protocol.ItemReadWindow{ItemBytes: new(32)},
			})
			if err != nil || len(pendingSnapshot.Items.Inputs) != 1 || pendingSnapshot.Items.Inputs[0].Delivery.UserItemID != steerItemID || pendingSnapshot.Items.Inputs[0].Delivery.Disposition != protocol.InputPending {
				t.Fatalf("pending steer: %+v, %v", pendingSnapshot, err)
			}
			if pendingSnapshot.Items.NextCursor == "" || len(pendingSnapshot.Requests) != 1 ||
				!slices.ContainsFunc(pendingSnapshot.Items.Data, func(item protocol.Item) bool { return item.Kind == protocol.ItemQuestion }) {
				t.Fatal("the recent history window did not preserve the open question")
			}
			if slices.ContainsFunc(pendingSnapshot.Items.Data, func(item protocol.Item) bool { return item.ID == steerItemID }) {
				t.Fatal("root input was applied before the child completed")
			}
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			host, api = open()
		}
		pending, err := api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: started.RunID})
		if err != nil || len(pending.Data) != 1 {
			t.Fatalf("question %d: %+v, %v", index+1, pending, err)
		}
		request := replyTo(pending.Data[0], "yes")
		if index < len(inputs) {
			request.Input = []protocol.InputBlock{{Kind: protocol.InputText, Text: inputs[index]}}
		}
		_, resumed, err := api.respondObserved(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		if index == questions-1 {
			waitForSignal(t, dispatched, "the resumed root to call its model")
			watching, cancel := context.WithCancel(ctx)
			defer cancel()
			view, changes, err := api.subscribe[*protocol.SessionView, protocol.SessionEvent](watching, delivery.SessionsWatch, protocol.WatchSessionRequest{
				GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID, ItemLimit: new(1)},
			})
			if err != nil {
				t.Fatal(err)
			}
			checkAnswers := func(view *protocol.SessionView, want protocol.InputObservation) {
				t.Helper()
				var count int
				for _, item := range view.Items.Data {
					if d := item.Body.Delivery; d != nil && d.Origin == protocol.DeliveryResponse && d.Observation == want {
						count++
					}
				}
				if count != len(inputs) {
					t.Errorf("watch shows %d earlier answer messages as %s, want %d", count, want, len(inputs))
				}
			}
			checkAnswers(view, protocol.ObservationPending)
			late := steerRequest(t, ctx, api, session.Key(), started.RunID, []protocol.InputBlock{{Kind: protocol.InputText, Text: lateSteer}})
			stale := late
			stale.Condition = steerCommand.Condition
			if failure := host.Endpoint().Invoke(ctx, delivery.RunsSteer, stale, runCommandOptions(host.Endpoint(), "previous-window-steering")).Failure; !errors.Is(failure, protocol.ErrConditionStale) {
				t.Fatalf("previous steer condition crossed a response: %v", failure)
			}
			admitted := host.Endpoint().Invoke(ctx, delivery.RunsSteer, late, runCommandOptions(host.Endpoint(), "late-steer-after-response"))
			if admitted.Failure != nil {
				t.Fatal(admitted.Failure)
			}
			// The watch must keep tracking the earlier answers across an unrelated change.
			lateID := admitted.Value.(*protocol.Delivery).UserItemID
			watch := &sessionObservation{view: view, cancel: cancel, rootID: started.RunID}
			watch.changes = func(yield func(protocol.SessionEvent, error) bool) {
				for event, err := range changes {
					if change := event.Change; change != nil && slices.ContainsFunc(change.Inputs, func(input protocol.InputRecord) bool {
						return input.Delivery.UserItemID == lateID && input.Delivery.Disposition == protocol.InputPending
					}) {
						close(releaseDispatch)
					}
					if !yield(event, err) {
						return
					}
				}
			}
			checkAnswers(awaitBoundary(t, watch, "observation of earlier inputs"), protocol.ObservationIncluded)
		}
		awaitBoundary(t, resumed, "answered question")
	}
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		var outcome []byte
		if finished != nil {
			outcome, _ = json.Marshal(finished.Run.Outcome)
		}
		t.Fatalf("Run did not deliver queued inputs: outcome=%s, %v", outcome, err)
	}
	receipt := recordedCommand[protocol.Delivery](t, ctx, host.Endpoint(), delivery.RunsSteer, options.IdempotencyKey)
	if receipt.UserItemID != steerItemID || receipt.RootRunID != started.RunID {
		t.Fatalf("steer receipt=%+v, want original input %q", receipt, steerItemID)
	}
	snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil || len(snapshot.Items.Inputs) != 0 || !slices.ContainsFunc(snapshot.Items.Data, func(item protocol.Item) bool {
		return item.ID == steerItemID && item.RunID == started.RunID && item.Body.Delivery != nil && item.Body.Delivery.Origin == protocol.DeliverySteer
	}) {
		t.Fatalf("the original steer has no committed user Item in the Session: %v", err)
	}

	exported, err := api.exportArchive(ctx, session.ID)
	if err != nil || exported == nil {
		t.Fatalf("exported archive present = %t, %v", exported != nil, err)
	}
	var applied []string
	for _, recorded := range exported.Runs {
		for _, encoded := range recorded.Messages {
			var message chat.Message
			if err := json.Unmarshal(encoded, &message); err != nil {
				t.Fatal(err)
			}
			if message.Role == chat.RoleUser && slices.Contains(expectedInputs, message.Text()) {
				applied = append(applied, message.Text())
			}
		}
	}
	if !slices.Equal(applied, expectedInputs) {
		t.Fatalf("durable conversation retained queued inputs %v", applied)
	}
}

// queuedInputsScript is the root and child model of the queued inputs scenario:
// the root delegates, the child asks its questions one at a time and must never
// see root inputs, and the root then needs every queued input in order.
type queuedInputsScript struct {
	task           string
	questions      int
	expectedInputs []string
	childEntered   chan<- struct{}
	releaseChild   <-chan struct{}
	// The root's first call after the delegate holds until the late steer is
	// admitted, so that steer can only reach a later call.
	dispatched      chan<- struct{}
	releaseDispatch <-chan struct{}
}

type queuedTranscript struct {
	child, delegateFinished, goalRead bool
	answered                          int
	received                          []string
}

func (s queuedInputsScript) read(request *chat.Request) queuedTranscript {
	var seen queuedTranscript
	for _, message := range request.Messages {
		if message.Role == chat.RoleUser {
			seen.child = seen.child || strings.Contains(message.Text(), s.task)
			if slices.Contains(s.expectedInputs, message.Text()) {
				seen.received = append(seen.received, message.Text())
			}
		}
		for _, part := range message.Parts {
			if part.ToolResult == nil {
				continue
			}
			switch part.ToolResult.Name {
			case "ask_user":
				seen.answered++
			case "delegate_task":
				seen.delegateFinished = true
			case "get_goal":
				seen.goalRead = true
			}
		}
	}
	return seen
}

func (s queuedInputsScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	seen := s.read(request)
	var call chat.ToolCall
	switch {
	case seen.child && len(seen.received) != 0:
		return nil, fmt.Errorf("child model received root inputs %v", seen.received)
	case seen.child && seen.answered == s.questions:
		return completedTextResponse("All questions were answered."), nil
	case seen.child:
		if seen.answered == 0 {
			if err := s.holdChild(ctx); err != nil {
				return nil, err
			}
		}
		call = chat.ToolCall{ID: fmt.Sprintf("question_%d", seen.answered), Name: "ask_user",
			Arguments: fmt.Sprintf(`{"questions":[{"question":"Answer question %d"}]}`, seen.answered+1)}
	case seen.delegateFinished && !seen.goalRead && slices.Equal(seen.received, s.expectedInputs[:len(s.expectedInputs)-1]):
		if err := s.holdDispatch(ctx); err != nil {
			return nil, err
		}
		call = chat.ToolCall{ID: "read_goal_after_inputs", Name: "get_goal", Arguments: "{}"}
	case seen.delegateFinished:
		if !slices.Equal(seen.received, s.expectedInputs) {
			return nil, fmt.Errorf("root model received queued inputs %v", seen.received)
		}
		if seen.goalRead {
			return completedTextResponse("The inputs arrived in order."), nil
		}
		call = chat.ToolCall{ID: "read_goal_after_inputs", Name: "get_goal", Arguments: "{}"}
	default:
		call = chat.ToolCall{ID: "delegate_questions", Name: "delegate_task",
			Arguments: fmt.Sprintf(`{"summary":"Three questions","instructions":%q}`, s.task)}
	}
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&message, chat.FinishReasonToolCalls,
		&chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
}

// holdChild announces the child's first call and waits for the test to steer
// the root before letting it ask.
func (s queuedInputsScript) holdDispatch(ctx context.Context) error {
	select {
	case s.dispatched <- struct{}{}:
	default:
	}
	select {
	case <-s.releaseDispatch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s queuedInputsScript) holdChild(ctx context.Context) error {
	select {
	case s.childEntered <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-s.releaseChild:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

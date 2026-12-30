package bootstrap

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestSteeringARootMidDelegationLandsAfterTheChildResult(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	childEntered := make(chan struct{}, 1)
	releaseChild := make(chan struct{})
	script := &steerDelegationScript{childEntered: childEntered, releaseChild: releaseChild}

	ctx := t.Context()
	host, api, _ := openProtocolRuntime(t, script)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "steer mid delegation",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate one child"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-childEntered:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("the delegated child never reached its provider call")
	}

	const guidance = "prefer the shorter approach"
	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if !root.Run.Actions.Steer.Allowed() {
		t.Fatalf("active root cannot receive input: %+v", root)
	}
	options := protocol.CommandOptions{IdempotencyKey: "steer-root-mid-delegation"}
	steer := protocol.SteerRunRequest{SessionKey: session.Key(), RootRunID: started.RunID, Condition: root.Run.Actions.Steer.Condition, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: guidance}}}
	other, err := api.command[*protocol.SessionInfo](ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: session.WorkspaceID, Title: "other session",
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		key  protocol.SessionKey
		want error
	}{
		{other.Key(), protocol.ErrNotFound},
		{protocol.SessionKey{SessionID: session.ID, HistoryID: other.HistoryID}, protocol.ErrHistoryChanged},
	} {
		misaddressed := steer
		misaddressed.SessionKey = test.key
		if _, err := api.command[*protocol.Delivery](ctx, delivery.RunsSteer, misaddressed); !errors.Is(err, test.want) {
			t.Fatalf("steer with %+v: got %v, want %v", test.key, err, test.want)
		}
		if _, err := api.query[*protocol.ItemPage](ctx, delivery.ItemsList, protocol.ListItemsRequest{SessionKey: test.key, RunID: started.RunID}); !errors.Is(err, test.want) {
			t.Fatalf("items with %+v: got %v, want %v", test.key, err, test.want)
		}
		if _, err := api.query[*protocol.Page[protocol.Trace]](ctx, delivery.TrajectoryList, protocol.ListTrajectoryRequest{SessionKey: test.key, RunID: started.RunID}); !errors.Is(err, test.want) {
			t.Fatalf("trajectory with %+v: got %v, want %v", test.key, err, test.want)
		}
	}
	invalid := steer
	invalid.Condition = "invalid"
	if failure := host.Endpoint().Invoke(ctx, delivery.RunsSteer, invalid, protocol.CommandOptions{IdempotencyKey: "steer-with-unissued-grant"}).Failure; !errors.Is(failure, protocol.ErrConditionStale) {
		t.Fatalf("steering with an unissued condition: %v", failure)
	}
	receipt, steerErr := host.Endpoint().Call[protocol.SteerRunRequest, *protocol.Delivery](ctx, delivery.RunsSteer, steer, options)
	if steerErr != nil || receipt.RootRunID != started.RunID || receipt.Origin != protocol.DeliverySteer || receipt.Disposition != protocol.InputPending || receipt.Observation != protocol.ObservationPending || receipt.AcceptedAt.IsZero() || receipt.Sequence == "" {
		t.Fatalf("steer the root mid-delegation: %+v %v", receipt, steerErr)
	}

	close(releaseChild)
	observed := awaitBoundary(t, events, "steered delegation tree")
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)

	script.mu.Lock()
	continuation := script.parentContinuation
	script.mu.Unlock()
	if len(continuation) == 0 {
		t.Fatal("the root never made a model request carrying the child's result")
	}
	toolResultAt, steerAt := -1, -1
	for index, message := range continuation {
		if message.Role == chat.RoleTool {
			toolResultAt = index
		}
		if message.Role == chat.RoleUser && strings.Contains(message.Text(), guidance) {
			steerAt = index
		}
	}
	if steerAt < 0 {
		t.Fatalf("the steer never reached the root's continuation: %+v", continuation)
	}
	if toolResultAt < 0 || steerAt < toolResultAt {
		t.Fatalf("steer at %d, Tool result at %d — guidance must follow the result it waited for",
			steerAt, toolResultAt)
	}

	childRunID := ""
	for _, item := range observed.Items.Data {
		if item.RunID == started.RunID {
			for _, id := range item.Body.ChildIDs {
				childRunID = id
			}
		}
	}
	if childRunID == "" {
		t.Fatalf("no child Run appeared in %d items", len(observed.Items.Data))
	}
	steer.RootRunID = childRunID
	options.IdempotencyKey = "steer-rejected-child-run"
	_, steerErr = host.Endpoint().Call[protocol.SteerRunRequest, *protocol.Delivery](ctx, delivery.RunsSteer, steer, options)
	if !errors.Is(steerErr, protocol.ErrInvalidParams) {
		t.Fatalf("steering a child Run = %v, want invalid_params", steerErr)
	}
}

// steerDelegationScript delegates one child that waits for the test's release,
// and records the parent's continuation request once the child result lands.
type steerDelegationScript struct {
	childEntered       chan<- struct{}
	releaseChild       <-chan struct{}
	mu                 sync.Mutex
	parentContinuation []chat.Message
}

func (s *steerDelegationScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	delegated, hasResult := false, false
	for _, message := range request.Messages {
		hasResult = hasResult || message.Role == chat.RoleTool
		if message.Role == chat.RoleUser && strings.Contains(message.Text(), "child work") {
			delegated = true
		}
	}
	meta := &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}}
	switch {
	case delegated:
		s.childEntered <- struct{}{}
		select {
		case <-s.releaseChild:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		done := chat.NewAssistantMessage(chat.NewTextPart("child done"))
		return chat.NewResponse(&done, chat.FinishReasonStop, meta)
	case hasResult:
		s.mu.Lock()
		s.parentContinuation = append([]chat.Message(nil), request.Messages...)
		s.mu.Unlock()
		stop := chat.NewAssistantMessage(chat.NewTextPart("parent done"))
		return chat.NewResponse(&stop, chat.FinishReasonStop, meta)
	default:
		call := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: "delegate_child", Name: "delegate_task",
			Arguments: `{"summary":"child","instructions":"child work"}`,
		}))
		return chat.NewResponse(&call, chat.FinishReasonToolCalls, meta)
	}
}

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
	model := delegateRestartModel{chat.ModelFunc(script.Call)}

	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ClientCapabilities: &protocol.ClientCapabilities{
			Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
		},
	})
	host, api, _ := openProtocolRuntime(t, model)
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "steer mid delegation",
	})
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
	root, err := api.GetRun(ctx, protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if !root.Run.Actions.Steer.Allowed {
		t.Fatalf("active root cannot receive input: %+v", root)
	}
	options := protocol.CallMetadata{IdempotencyKey: "steer-root-mid-delegation", RequestMeta: waitingChildCancellationMeta()}
	steer := protocol.SteerRunRequest{SessionKey: session.Key(), RootRunID: started.RunID, Condition: root.Run.Actions.Steer.Condition.Token, Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: guidance}}}
	invalid := steer
	invalid.Condition = "invalid"
	if failure := host.Endpoint().Invoke(ctx, delivery.RunsSteer, invalid, protocol.CallMetadata{IdempotencyKey: "steer-with-unissued-grant", RequestMeta: options.RequestMeta}).Failure; !errors.Is(failure, protocol.ErrConditionStale) {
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
	for _, item := range observed.Items {
		if item.RunID == started.RunID {
			for _, id := range item.Body.ChildIDs {
				childRunID = id
			}
		}
	}
	if childRunID == "" {
		t.Fatalf("no child Run appeared in %d items", len(observed.Items))
	}
	steer.RootRunID = childRunID
	options.IdempotencyKey = "steer-rejected-child-run"
	_, steerErr = host.Endpoint().Call[protocol.SteerRunRequest, *protocol.Delivery](ctx, delivery.RunsSteer, steer, options)
	if !errors.Is(steerErr, protocol.ErrRunNotRoot) {
		t.Fatalf("steering a child Run = %v, want run_not_root", steerErr)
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
		return chat.NewResponse(&chat.Output{Message: &done, FinishReason: chat.FinishReasonStop}, meta)
	case hasResult:
		s.mu.Lock()
		s.parentContinuation = append([]chat.Message(nil), request.Messages...)
		s.mu.Unlock()
		stop := chat.NewAssistantMessage(chat.NewTextPart("parent done"))
		return chat.NewResponse(&chat.Output{Message: &stop, FinishReason: chat.FinishReasonStop}, meta)
	default:
		call := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: "delegate_child", Name: "delegate_task",
			Arguments: `{"summary":"child","instructions":"child work"}`,
		}))
		return chat.NewResponse(&chat.Output{Message: &call, FinishReason: chat.FinishReasonToolCalls}, meta)
	}
}

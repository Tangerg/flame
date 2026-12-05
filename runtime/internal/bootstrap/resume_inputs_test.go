package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/scope/core/chat"
)

func TestQueuedUserInputsReachTheRootModelAfterRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	const task = "ask three questions in sequence"
	const questions = 3
	const steer = "root guidance while the child was working"
	inputs := []string{"extra context from first answer", "extra context from second answer"}
	expectedInputs := append([]string{steer}, inputs...)
	childEntered := make(chan struct{}, 1)
	releaseChild := make(chan struct{})
	model := delegateRestartModel{chat.ModelFunc(queuedInputsScript{
		task: task, questions: questions, expectedInputs: expectedInputs,
		childEntered: childEntered, releaseChild: releaseChild,
	}.Call)}
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features:       map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
			InterruptTypes: []protocol.InterruptType{protocol.InterruptQuestion},
		},
	})
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "Consecutive questions",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Delegate the questions."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	opening := collectRunEvents(events)
	select {
	case <-childEntered:
	case finished := <-opening:
		t.Fatalf("opening ended before the child model: %v", finished.err)
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("timed out waiting for the child model")
	}
	options := runCommandOptions(host.Endpoint(), "pending-root-steer", protocol.InterruptApproval)
	steered := host.Endpoint().Invoke(ctx, delivery.RunsSteer, protocol.SteerRunRequest{
		RunID: started.RunID, ExpectedSegmentID: started.SegmentID,
		Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: steer}},
	}, options)
	if steered.Failure != nil {
		t.Fatal(steered.Failure)
	}
	steerItemID := steered.Value.(*protocol.SteerRunResponse).UserItemID
	close(releaseChild)
	waitForRunEvents(t, opening, "first question")

	for index := range questions {
		if index == questions-1 {
			pendingSnapshot, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{
				SessionID: session.ID, ItemReadWindow: protocol.ItemReadWindow{ItemByteLimit: new(32)},
			})
			if err != nil || len(pendingSnapshot.UnappliedSteerInputs) != 1 || pendingSnapshot.UnappliedSteerInputs[0].UserItemID != steerItemID {
				t.Fatalf("pending steer: %+v, %v", pendingSnapshot, err)
			}
			if pendingSnapshot.BeforeItems == "" || len(pendingSnapshot.Interrupts) != 1 ||
				!slices.ContainsFunc(pendingSnapshot.Items, func(item protocol.Item) bool { return item.Type == protocol.ItemTypeQuestion }) {
				t.Fatal("the recent history window did not preserve the open question")
			}
			if slices.ContainsFunc(pendingSnapshot.Items, func(item protocol.Item) bool { return item.ID == steerItemID }) {
				t.Fatal("root input was applied before the child completed")
			}
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			host, api = openProtocolRuntime(t, model)
		}
		pending, err := api.ListInterrupts(ctx, protocol.ListInterruptsRequest{RootRunID: started.RunID})
		if err != nil || len(pending.Data) != 1 || len(pending.Data[0].Interrupts) != 1 {
			t.Fatalf("question %d: %+v, %v", index+1, pending, err)
		}
		request := protocol.ResumeRunRequest{
			RunID: started.RunID,
			Responses: []protocol.InterruptResponse{{
				ItemID:   pending.Data[0].Interrupts[0].ItemID,
				Response: protocol.InterruptResponseValue{Type: protocol.InterruptResponseAnswer, Answers: [][]string{{"yes"}}},
			}},
		}
		if index < len(inputs) {
			request.Input = []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: inputs[index]}}
		}
		_, resumed, err := api.ResumeRun(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		waitForRunEvents(t, collectRunEvents(resumed), "answered question")
	}
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		var outcome []byte
		if finished != nil {
			outcome, _ = json.Marshal(finished.Outcome)
		}
		t.Fatalf("Run did not deliver queued inputs: outcome=%s, %v", outcome, err)
	}
	receipt, err := host.Endpoint().Call[protocol.GetRunAcceptanceRequest, *protocol.RunAcceptance](ctx, delivery.RunsGetAcceptance, protocol.GetRunAcceptanceRequest{
		Namespace: options.IdempotencyNamespace, Key: options.IdempotencyKey, Operation: protocol.RunCommandSteer,
	}, protocol.CallMetadata{})
	if err != nil || receipt.Type != protocol.RunAcceptanceAccepted || receipt.UserItemID != steerItemID {
		t.Fatalf("steer receipt=%+v, %v, want original input %q", receipt, err, steerItemID)
	}
	snapshot, err := api.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil || len(snapshot.UnappliedSteerInputs) != 0 || !slices.ContainsFunc(snapshot.Items, func(item protocol.Item) bool {
		return item.ID == steerItemID && item.RunID == started.RunID && item.InputOrigin == protocol.UserInputSteer
	}) {
		t.Fatalf("the original steer has no committed user Item in the Session: %v", err)
	}

	exported, err := api.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil || exported.Artifact == nil {
		t.Fatalf("expected Session artifact: %v", err)
	}
	var applied []string
	for _, encoded := range exported.Artifact.Messages {
		var message chat.Message
		if err := json.Unmarshal(encoded, &message); err != nil {
			t.Fatal(err)
		}
		if message.Role == chat.RoleUser && slices.Contains(expectedInputs, message.Text()) {
			applied = append(applied, message.Text())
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
}

type queuedTranscript struct {
	child, delegateFinished bool
	answered                int
	received                []string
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
	case seen.delegateFinished:
		if !slices.Equal(seen.received, s.expectedInputs) {
			return nil, fmt.Errorf("root model received queued inputs %v", seen.received)
		}
		return completedTextResponse("The inputs arrived in order."), nil
	default:
		call = chat.ToolCall{ID: "delegate_questions", Name: "delegate_task",
			Arguments: fmt.Sprintf(`{"summary":"Three questions","instructions":%q}`, s.task)}
	}
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls},
		&chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
}

// holdChild announces the child's first call and waits for the test to steer
// the root before letting it ask.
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

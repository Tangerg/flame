package bootstrap

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestCancelingTheRootMidDelegationCancelsTheWholeTree(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	childEntered := make(chan string, 2)
	model := delegateRestartModel{chat.ModelFunc(cancelTreeScript{childEntered: childEntered}.Call)}

	ctx := t.Context()
	_, api, _ := openProtocolRuntime(t, model)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "root cancel mid delegation",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	entered := make(map[string]bool, 2)
	deadline := time.NewTimer(lifecycleWaitBudget(t))
	defer deadline.Stop()
	for len(entered) < 2 {
		select {
		case name := <-childEntered:
			entered[name] = true
		case <-deadline.C:
			t.Fatalf("only %d delegated children reached a provider call", len(entered))
		}
	}

	request := cancelRequest(t, api, started.RunID, "stop the whole tree")
	cancelAt := time.Now()
	canceled, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", request)
	if err != nil || canceled == nil || canceled.Outcome == nil || canceled.Outcome.Detail != request.Reason {
		elapsed := time.Since(cancelAt)
		actual, readErr := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
		if readErr != nil {
			t.Fatalf("cancel failed after %s: %+v, %v; cannot read the original Run: %v", elapsed, canceled, err, readErr)
		}
		t.Fatalf("the canceled delegation did not settle after %s: %+v, %v (%v); committed root: %s %+v", elapsed, canceled, err, errors.Unwrap(err), actual.Run.Status, actual.Run.Outcome)
	}
	observed := awaitBoundary(t, events, "canceled delegation tree")

	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if root.Run.Outcome == nil || root.Run.Outcome.Kind != runoutcome.Canceled || root.Run.Outcome.Detail != request.Reason ||
		len(root.Effects) != 0 {
		t.Fatalf("the root did not retain its cancellation: %+v", root.Run.Outcome)
	}

	childRunIDs := map[string]struct{}{}
	for _, item := range observed.Items.Data {
		if item.RunID == started.RunID {
			for _, id := range item.Body.ChildIDs {
				childRunIDs[id] = struct{}{}
			}
		}
	}
	if len(childRunIDs) != 2 {
		t.Fatalf("child Runs in the stream = %d, want both", len(childRunIDs))
	}
	for childRunID := range childRunIDs {
		child, childErr := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, childRunID))
		if childErr != nil {
			t.Fatal(childErr)
		}
		if child.Run.Outcome == nil || child.Run.Outcome.Kind != runoutcome.Canceled || child.Run.Outcome.Detail != request.Reason ||
			len(child.Effects) != 0 || child.Run.FinishedAt.After(root.Run.FinishedAt) {
			t.Fatalf("child %s did not finish its cancellation before the root: %+v", childRunID, child.Run.Outcome)
		}
	}

	items, err := api.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc,
		IncludeChildren: new(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	delegateSettled := 0
	for _, item := range items.Data {
		if item.State == protocol.ItemOpen {
			t.Fatalf("item %q (%s) is still running after the tree was canceled", item.ID, item.Kind)
		}
		if item.Body.Tool != nil && item.Body.Tool.Name == "delegate_task" {
			if item.FinishedAt.IsZero() || item.FinishedAt.After(root.Run.FinishedAt) {
				t.Fatalf("delegation %q finished at %v, outside the root Run ending at %v", item.ID, item.FinishedAt, root.Run.FinishedAt)
			}
			delegateSettled++
		}
	}
	if delegateSettled != 2 {
		t.Fatalf("settled delegate_task Items = %d among %d items, want both",
			delegateSettled, len(items.Data))
	}

	if _, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "after the cancel"}}, nil); err != nil {
		t.Fatalf("start after cancel = %v, want the Session slot freed", err)
	}
}

func TestCancelingOneChildMidReplyLeavesItsParentRunning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	childEntered, answer := make(chan string, 2), make(chan struct{})
	model := delegateRestartModel{chat.ModelFunc(cancelTreeScript{childEntered: childEntered, answer: answer}.Call)}

	ctx := t.Context()
	_, api, _ := openProtocolRuntime(t, model)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel one of two children",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case <-childEntered:
		case <-time.After(lifecycleWaitBudget(t)):
			t.Fatal("a delegated child did not reach its provider call")
		}
	}
	listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	child := listed.Data[slices.IndexFunc(listed.Data, func(run protocol.Run) bool { return run.ParentRunID == started.RunID })]
	canceled, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, child.ID, "one part is enough"))
	if err != nil || canceled.Outcome == nil || canceled.Outcome.Kind != runoutcome.Canceled {
		t.Fatalf("the child did not finish its cancellation: %+v, %v", canceled, err)
	}
	close(answer)
	awaitBoundary(t, events, "the parent of a canceled child")

	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if root.Run.Outcome == nil || root.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("canceling one child ended its parent as %+v", root.Run.Outcome)
	}
	if _, _, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "after the cancel"}}, nil); err != nil {
		t.Fatalf("start after canceling one child = %v, want the Session to continue", err)
	}
}

func TestCancelingBothChildrenAtOnceLeavesTheirParentRunning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	childEntered := make(chan string, 2)
	ctx := t.Context()
	host, api, _ := openProtocolRuntime(t, delegateRestartModel{chat.ModelFunc(cancelTreeScript{childEntered: childEntered}.Call)})
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "cancel both children",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both children"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case <-childEntered:
		case <-time.After(lifecycleWaitBudget(t)):
			t.Fatal("a delegated child did not reach its provider call")
		}
	}
	listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	stops := make(map[string]<-chan stopReply)
	for _, run := range listed.Data {
		if run.ParentRunID == started.RunID {
			stops[run.ID] = stopAside(ctx, host, cancelRequest(t, api, run.ID, "neither is needed"), stopKey(fixtureCommandKey(run.ID)))
		}
	}
	if len(stops) != 2 {
		t.Fatalf("the parent has %d running children, want both", len(stops))
	}
	for id, stop := range stops {
		reply, err := awaitStop(t, stop)
		requireStopEnded(t, reply, err, id, runoutcome.Canceled, "neither is needed")
	}
	awaitBoundary(t, events, "the parent of two canceled children")
	root, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || root.Run.Outcome == nil || root.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("canceling both children ended their parent: %+v, %v", root, err)
	}
}

// cancelTreeScript delegates two children that wait for answer. One canceled
// first fails as a provider does when its open exchange is abandoned.
type cancelTreeScript struct {
	childEntered chan<- string
	answer       <-chan struct{}
}

func (s cancelTreeScript) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	delegatedChild, hasResult := delegatedChildOf(request)
	meta := &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}}
	switch {
	case delegatedChild != "":
		s.childEntered <- delegatedChild
		select {
		case <-s.answer:
			report := chat.NewAssistantMessage(chat.NewTextPart("child done"))
			return chat.NewResponse(&report, chat.FinishReasonStop, meta)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case hasResult:
		stop := chat.NewAssistantMessage(chat.NewTextPart("parent done"))
		return chat.NewResponse(&stop, chat.FinishReasonStop, meta)
	default:
		call := chat.NewAssistantMessage(
			chat.NewToolCallPart(chat.ToolCall{
				ID: "delegate_a", Name: "delegate_task",
				Arguments: `{"summary":"A","instructions":"child work A"}`,
			}),
			chat.NewToolCallPart(chat.ToolCall{
				ID: "delegate_b", Name: "delegate_task",
				Arguments: `{"summary":"B","instructions":"child work B"}`,
			}),
		)
		return chat.NewResponse(&call, chat.FinishReasonToolCalls, meta)
	}
}

// delegatedChildOf names the child whose work the request carries, and reports
// whether the request already holds a tool result.
func delegatedChildOf(request *chat.Request) (string, bool) {
	delegatedChild, hasResult := "", false
	for _, message := range request.Messages {
		hasResult = hasResult || message.Role == chat.RoleTool
		if message.Role != chat.RoleUser {
			continue
		}
		for _, name := range []string{"child work A", "child work B"} {
			if strings.Contains(message.Text(), name) {
				delegatedChild = name
			}
		}
	}
	return delegatedChild, hasResult
}

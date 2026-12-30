package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestProtocolCompletesAllDelegates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	model := completeAllDelegatesScript{calls: &calls}
	ctx := t.Context()
	options := protocol.CommandOptions{}
	host, api, _ := openProtocolRuntime(t, model)
	endpoint := host.Endpoint()
	createOptions := options
	createOptions.IdempotencyKey = "delegate-completion-create"
	created := endpoint.Invoke(ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "independent child completion",
	}}, createOptions)
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	session := created.Value.(*protocol.SessionInfo)
	startOptions := options
	startOptions.IdempotencyKey = "delegate-completion-start"
	observing := observeBefore(t, ctx, api, session.ID)
	started := endpoint.Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(session),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "delegate both tasks"}},
	}, startOptions)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	rootRunID := started.Value.(*protocol.Started).RunID
	observing.rootID = rootRunID
	change := awaitBoundary(t, observing, "completed tree")
	if last := change.Info.LastRoot; last == nil || last.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("missing tree outcome: %+v", change.Info)
	}
	listed := endpoint.Invoke(ctx, delivery.RunsList, protocol.ListRunsRequest{
		SessionID: session.ID, IncludeChildren: true,
	}, options)
	if listed.Failure != nil {
		t.Fatal(listed.Failure)
	}
	finished := listed.Value.(*protocol.Page[protocol.Run])
	if len(finished.Data) != 3 || calls.Load() != 4 {
		t.Fatalf("tree = %d Runs, %d provider calls; want 3 Runs using 4 calls", len(finished.Data), calls.Load())
	}
	window := endpoint.Invoke(ctx, delivery.Name("sessions.snapshot"), protocol.GetSessionSnapshotRequest{
		SessionID: session.ID, IncludeChildren: new(false), ItemLimit: new(2),
	}, options)
	if window.Failure != nil {
		t.Fatal(window.Failure)
	}
	view := window.Value.(*protocol.SessionView)
	if len(view.Items.Data) != 2 || view.Items.NextCursor == "" {
		t.Fatalf("root history did not fill the bounded window: %d items, cursor %q", len(view.Items.Data), view.Items.NextCursor)
	}
	query := protocol.ListItemsRequest{SessionKey: session.Key(), Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Cursor: view.Items.NextCursor}}
	if changed := endpoint.Invoke(ctx, delivery.ItemsList, query, options); !errors.Is(changed.Failure, protocol.ErrCursorInvalid) {
		t.Fatalf("child-inclusive history accepted a root-only cursor: %v", changed.Failure)
	}
	query.IncludeChildren = new(false)
	older := endpoint.Invoke(ctx, delivery.ItemsList, query, options)
	if older.Failure != nil {
		t.Fatal(older.Failure)
	}
	page := older.Value.(*protocol.ItemPage)
	if len(page.Data) == 0 || page.NextCursor != "" {
		t.Fatalf("unexpected remainder of root history: %d items, cursor %q", len(page.Data), page.NextCursor)
	}
	for _, item := range slices.Concat(view.Items.Data, page.Data) {
		if item.RunID != rootRunID {
			t.Fatalf("root history contained child item %s from %s", item.ID, item.RunID)
		}
	}
	tree, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID, RootRunID: rootRunID})
	if err != nil || !slices.EqualFunc(tree.Items.Data, change.Items.Data, func(a, b protocol.Item) bool { return a.ID == b.ID }) {
		t.Fatalf("selected history lost part of the delegated tree: %+v, %v", tree, err)
	}
	completedChildren := 0
	for _, value := range finished.Data {
		read := endpoint.Invoke(ctx, delivery.ItemsList, protocol.ListItemsRequest{SessionKey: value.Key(), RunID: value.ID, Order: protocol.ItemOrderAsc, IncludeChildren: new(false)}, options)
		if read.Failure != nil {
			t.Fatal(read.Failure)
		}
		want := "child completed"
		if value.ID == rootRunID {
			want = "all done"
		}
		page := read.Value.(*protocol.ItemPage)
		for _, item := range page.Data {
			if item.RunID != value.ID {
				t.Fatalf("item %s escaped filter for run %s", item.ID, value.ID)
			}
		}
		if value.ID != rootRunID && !slices.ContainsFunc(change.Items.Data, func(item protocol.Item) bool {
			return item.ID == value.SpawnedByItemID && item.RunID == rootRunID && slices.Contains(item.Body.ChildIDs, value.ID)
		}) {
			t.Fatalf("child %s missing from delegation %s", value.ID, value.SpawnedByItemID)
		}
		if value.ID != rootRunID {
			if _, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID, RootRunID: value.ID}); !errors.Is(err, protocol.ErrInvalidParams) {
				t.Fatalf("a child selected as a root: %v", err)
			}
			read := protocol.CommandOptions{}
			for _, reply := range []protocol.OperationResult{
				endpoint.Invoke(ctx, delivery.RunsGet, protocol.GetRunRequest{SessionKey: session.Key(), RunID: value.ID}, read),
				endpoint.Invoke(ctx, delivery.ItemsList, protocol.ListItemsRequest{SessionKey: value.Key(), RunID: value.ID, Order: protocol.ItemOrderAsc}, read),
				endpoint.Invoke(ctx, delivery.TrajectoryList, protocol.ListTrajectoryRequest{SessionKey: value.Key(), RunID: value.ID}, read),
			} {
				if reply.Failure != nil || reply.Value == nil {
					t.Fatalf("child history inaccessible: %+v", reply)
				}
			}
		}
		persistedAnswers := committedAnswers(t, value.ID, page.Data, want)
		streamedAnswers := committedAnswers(t, value.ID, change.Items.Data, want)
		if persistedAnswers != 1 || streamedAnswers != 1 {
			t.Fatalf("Run %s has %d durable and %d streamed answers, want one each", value.ID, persistedAnswers, streamedAnswers)
		}
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil {
			t.Fatalf("unfinished Run: %+v", value)
		}
		wantInput := int64(2)
		if value.ID == rootRunID {
			wantInput = 4
		}
		detail, err := endpoint.Call[protocol.GetRunRequest, *protocol.RunDetail](ctx, delivery.RunsGet, protocol.GetRunRequest{SessionKey: value.Key(), RunID: value.ID}, options)
		if err != nil {
			t.Fatal(err)
		}
		if detail.Run.Usage.Tokens == nil || detail.Run.Usage.Tokens.Input != strconv.FormatInt(wantInput, 10) {
			t.Fatalf("Run usage includes another process: %+v, want %d input tokens", detail.Run.Usage, wantInput)
		}
		if detail.Run.Outcome == nil || detail.Run.Outcome.Kind != value.Outcome.Kind {
			t.Fatalf("run %s has inconsistent outcome: %+v", value.ID, detail.Run)
		}
		if value.ID != rootRunID && value.Outcome.Kind == runoutcome.Completed {
			if detail.Run.Usage.Calls != 1 {
				t.Fatalf("completed child used %d calls, want 1", detail.Run.Usage.Calls)
			}
			completedChildren++
			continue
		}
		if value.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("Run %s ended as %s, want completed", value.ID, value.Outcome.Kind)
		}
	}
	if completedChildren != 2 {
		t.Fatalf("completed children = %d, want both children", completedChildren)
	}
	usageRead := endpoint.Invoke(ctx, delivery.UsageReport, protocol.UsageReportRequest{SessionID: session.ID}, options)
	if usageRead.Failure != nil {
		t.Fatal(usageRead.Failure)
	}
	usage := usageRead.Value.(*protocol.UsageReport)
	if usage.Totals.Tokens.Input != "8" || usage.Totals.Tokens.Output != "4" {
		t.Fatalf("session lost process-owned usage: %+v, want 8 input and 4 output tokens", usage)
	}
	summaryRead := endpoint.Invoke(ctx, delivery.UsageReport, protocol.UsageReportRequest{}, options)
	if summaryRead.Failure != nil {
		t.Fatal(summaryRead.Failure)
	}
	summary := summaryRead.Value.(*protocol.UsageReport)
	if summary.Totals.Tokens.Input != "8" || summary.Totals.Tokens.Output != "4" || summary.Runs != 3 || summary.Sessions != 1 {
		t.Fatalf("summary lost process-owned usage: %+v", summary)
	}
	archive, err := api.exportArchive(ctx, session.ID)
	if err != nil || len(archive.Runs) != 3 || archive.Runs[0].ID != rootRunID {
		t.Fatalf("archive lost the delegation order: %v", err)
	}
	archive.Runs[0], archive.Runs[1] = archive.Runs[1], archive.Runs[0]
	if _, err := previewArchive(ctx, endpoint, *archive, ""); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("child restored ahead of its parent: %v", err)
	}
}

// completeAllDelegatesScript delegates two children that complete at once and
// finishes the parent when their results arrive.
type completeAllDelegatesScript struct{ calls *atomic.Int32 }

func (s completeAllDelegatesScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	s.calls.Add(1)
	for _, message := range request.Messages {
		if message.Role != chat.RoleTool {
			continue
		}
		for _, part := range message.Parts {
			if received := string(part.ToolResult.Output.Details); received != `{"reply":"child completed"}` {
				return nil, fmt.Errorf("the caller received %s", received)
			}
		}
		return completedWithUsage("all done"), nil
	}
	for _, message := range request.Messages {
		if message.Role == chat.RoleUser && strings.Contains(message.Text(), "finish child") {
			return completedWithUsage("child completed"), nil
		}
	}
	message := chat.NewAssistantMessage(
		chat.NewToolCallPart(chat.ToolCall{ID: "delegate_a", Name: "delegate_task", Arguments: `{"summary":"A","instructions":"finish child A"}`}),
		chat.NewToolCallPart(chat.ToolCall{ID: "delegate_b", Name: "delegate_task", Arguments: `{"summary":"B","instructions":"finish child B"}`}),
	)
	return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{
		Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
	})
}

func completedWithUsage(text string) *chat.Response {
	response := completedTextResponse(text)
	response.Metadata = &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}}
	return response
}

// committedAnswers counts a Run's durable assistant answers, each of which must
// be the completed text the Run produced.
func committedAnswers(t *testing.T, runID string, items []protocol.Item, want string) int {
	t.Helper()
	answers := 0
	for _, item := range items {
		if item.RunID != runID || item.Kind != protocol.ItemAssistant {
			continue
		}
		answers++
		if item.State != protocol.ItemSettled || len(item.Body.Blocks) != 1 || item.Body.Blocks[0].Text != want {
			t.Fatalf("Run %s lost its committed answer: %+v", runID, item)
		}
	}
	return answers
}

func TestChildRunLimitHoldsThroughAPause(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	model := chat.ModelFunc(func(_ context.Context, req *chat.Request) (*chat.Response, error) {
		for _, m := range req.Messages {
			if m.Role == chat.RoleTool {
				return completedTextResponse("continued"), nil
			}
			if m.Role == chat.RoleUser && strings.Contains(m.Text(), "wait for input") {
				return toolCallResponse(chat.ToolCall{ID: "ask", Name: "ask_user", Arguments: `{"questions":[{"question":"Proceed?"}]}`}), nil
			}
		}
		var parts []chat.Part
		for n := range 5 {
			parts = append(parts, chat.NewToolCallPart(chat.ToolCall{
				ID: fmt.Sprintf("child_%d", n), Name: "delegate_task",
				Arguments: fmt.Sprintf(`{"summary":"Child %d","instructions":"wait for input %d"}`, n, n),
			}))
		}
		message := chat.NewAssistantMessage(parts...)
		return &chat.Response{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil
	})
	_, api, _ := openProtocolRuntime(t, model)
	info, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)},
	})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, info.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Start five siblings."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	change := awaitBoundary(t, events, "child run limit")
	listed, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: info.ID, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Requests) != 4 || len(listed.Data) != 5 {
		t.Fatalf("got %d questions across %d runs, want four waiting children and their parent", len(change.Requests), len(listed.Data))
	}
	if _, err := api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, api, started.RunID, "stop all siblings")); err != nil {
		t.Fatal(err)
	}
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
}

func TestRepeatedChildCommitKeepsOneOutcome(t *testing.T) {
	if !disttest.RunSQLiteFixture(t, lifecycleWaitBudget(t)) {
		return
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	const cut = "AFTER UPDATE OF ending ON runs WHEN NEW.ending IS NOT NULL AND NEW.parent_run_id IS NOT NULL"
	replayed := make(chan error, 1)
	stores := interceptCommit(t, home, cut, func(_ context.Context, repeat func() error) error {
		replayed <- repeat()
		return errors.New("lost acknowledgement of the child's terminal commit")
	})
	var calls atomic.Int32
	_, api := buildProtocolRuntime(t, protocolRuntimeConfig(t, stores, completeAllDelegatesScript{calls: &calls}))
	info, err := api.command[*protocol.SessionInfo](t.Context(), "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)},
	})
	if err != nil {
		t.Fatal(err)
	}
	runContextTurn(t, api, info.ID, "delegate both tasks")
	select {
	case err := <-replayed:
		if err != nil {
			t.Fatalf("repeating a committed child outcome: %v", err)
		}
	default:
		t.Fatal("no child outcome was committed")
	}
	if calls.Load() != 4 {
		t.Fatalf("got %d model calls, want two for the parent and one per child", calls.Load())
	}
}

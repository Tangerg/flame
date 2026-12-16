package bootstrap

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runevent"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestProtocolCompletesAllDelegates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var calls atomic.Int32
	model := delegateRestartModel{chat.ModelFunc(completeAllDelegatesScript{calls: &calls}.Call)}
	ctx := t.Context()
	options := protocol.CallMetadata{RequestMeta: protocol.RequestMeta{
		ProtocolVersion: new(protocol.Version),
		ClientCapabilities: &protocol.ClientCapabilities{
			Features: map[string]protocol.FeaturePreference{protocol.FeatureChildRuns: {Enabled: true}},
		},
	}}
	host, _, _ := openProtocolRuntime(t, model)
	endpoint := host.Endpoint()
	created := endpoint.Invoke(ctx, delivery.SessionsCreate, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "independent child completion",
	}, options)
	if created.Failure != nil {
		t.Fatal(created.Failure)
	}
	session := created.Value.(*protocol.Session)
	startOptions := options
	startOptions.IdempotencyKey = "delegate-completion-start"
	started := endpoint.Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "delegate both tasks"}},
	}, startOptions)
	if started.Failure != nil {
		t.Fatal(started.Failure)
	}
	rootRunID := started.Value.(*protocol.StartRunResponse).RunID
	streamed, answers := streamedDelegateOutcomes(t, started.Events)
	listed := endpoint.Invoke(ctx, delivery.RunsList, protocol.ListRunsRequest{
		SessionID: session.ID, IncludeDescendants: true,
	}, options)
	if listed.Failure != nil {
		t.Fatal(listed.Failure)
	}
	finished := listed.Value.(*protocol.Page[protocol.RunRef])
	if len(finished.Data) != 3 || calls.Load() != 4 {
		t.Fatalf("tree = %d Runs, %d provider calls; want 3 Runs using 4 calls", len(finished.Data), calls.Load())
	}
	completedChildren := 0
	for _, value := range finished.Data {
		read := endpoint.Invoke(ctx, delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: value.ID}}, options)
		if read.Failure != nil {
			t.Fatal(read.Failure)
		}
		want := "child completed"
		if value.ID == rootRunID {
			want = "all done"
		}
		page := read.Value.(*protocol.ListItemsResponse)
		for _, related := range finished.Data {
			inPage := slices.ContainsFunc(page.Runs, func(run protocol.RunRef) bool { return run.ID == related.ID })
			wantRelated := value.ID == rootRunID || related.ID == rootRunID || related.ID == value.ID
			if inPage != wantRelated {
				t.Fatalf("Items for Run %q include Run %q = %t, want %t", value.ID, related.ID, inPage, wantRelated)
			}
		}
		if value.ID != rootRunID {
			limited := protocol.CallMetadata{}
			for _, reply := range []protocol.OperationResult{
				endpoint.Invoke(ctx, delivery.RunsGet, protocol.GetRunRequest{RunID: value.ID}, limited),
				endpoint.Invoke(ctx, delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: value.ID}}, limited),
				endpoint.Invoke(ctx, delivery.Name("modelInvocations.list"), protocol.ListModelInvocationsRequest{RunID: value.ID}, limited),
			} {
				if !errors.Is(reply.Failure, protocol.ErrCapabilityNotNeg) {
					t.Fatalf("child history without negotiated access: %+v", reply)
				}
			}
		}
		persistedAnswers := committedAnswers(t, value.ID, page.Data, want)
		if persistedAnswers != 1 || answers[value.ID] != 1 {
			t.Fatalf("Run %s has %d durable and %d streamed answers, want one each", value.ID, persistedAnswers, answers[value.ID])
		}
		if value.Status != protocol.RunStatusFinished || value.Outcome == nil {
			t.Fatalf("unfinished Run: %+v", value)
		}
		wantInput := int64(2)
		if value.ID == rootRunID {
			wantInput = 4
		}
		if value.Metrics.Usage == nil || value.Metrics.Usage.InputTokens != wantInput {
			t.Fatalf("Run usage includes another process: %+v, want %d input tokens", value.Metrics.Usage, wantInput)
		}
		if streamed[value.ID] != value.Outcome.Type {
			t.Fatalf("Run %s stream outcome %s differs from durable %s", value.ID, streamed[value.ID], value.Outcome.Type)
		}
		if value.ID != rootRunID && value.Outcome.Type == runoutcome.Completed {
			if value.Metrics.Steps != 1 {
				t.Fatalf("completed child used %d calls, want 1", value.Metrics.Steps)
			}
			completedChildren++
			continue
		}
		if value.Outcome.Type != runoutcome.Completed {
			t.Fatalf("Run %s ended as %s, want completed", value.ID, value.Outcome.Type)
		}
	}
	if completedChildren != 2 {
		t.Fatalf("completed children = %d, want both children", completedChildren)
	}
	usageRead := endpoint.Invoke(ctx, delivery.UsageSession, protocol.SessionUsageRequest{SessionID: session.ID}, options)
	if usageRead.Failure != nil {
		t.Fatal(usageRead.Failure)
	}
	usage := usageRead.Value.(*protocol.SessionUsage)
	if usage.Total.InputTokens != 8 || usage.Total.OutputTokens != 4 {
		t.Fatalf("session lost process-owned usage: %+v, want 8 input and 4 output tokens", usage)
	}
	summaryRead := endpoint.Invoke(ctx, delivery.UsageSummary, protocol.UsageSummaryRequest{}, options)
	if summaryRead.Failure != nil {
		t.Fatal(summaryRead.Failure)
	}
	summary := summaryRead.Value.(*protocol.UsageSummary)
	if summary.Total.InputTokens != 8 || summary.Total.OutputTokens != 4 || summary.Runs != 3 || summary.Sessions != 1 {
		t.Fatalf("summary lost process-owned usage: %+v", summary)
	}
}

// completeAllDelegatesScript delegates two children that complete at once and
// finishes the parent when their results arrive.
type completeAllDelegatesScript struct{ calls *atomic.Int32 }

func (s completeAllDelegatesScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	s.calls.Add(1)
	for _, message := range request.Messages {
		if message.Role == chat.RoleTool {
			return completedWithUsage("all done"), nil
		}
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
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{
		Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
	})
}

func completedWithUsage(text string) *chat.Response {
	response := completedTextResponse(text)
	response.Metadata = &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}}
	return response
}

// streamedDelegateOutcomes drains the tree's stream, requiring each Run to emit
// exactly one assistant answer before its terminal, and returns every Run's
// streamed outcome and answer count.
func streamedDelegateOutcomes(t *testing.T, events iter.Seq2[any, error]) (map[string]runoutcome.Kind, map[string]int) {
	t.Helper()
	streamed := make(map[string]runoutcome.Kind)
	answers := make(map[string]int)
	for value, err := range events {
		if err != nil {
			t.Fatal(err)
		}
		event := value.(protocol.RunEvent)
		if event.Event.Type == runevent.ItemCompleted && event.Event.Item.Type == protocol.ItemTypeAgentMessage {
			answers[event.RunID]++
		}
		if event.Event.Type == runevent.SegmentFinished && event.Event.Run.Outcome != nil {
			if answers[event.RunID] != 1 {
				t.Fatalf("Run %s ended with %d assistant answers, want one before its terminal", event.RunID, answers[event.RunID])
			}
			streamed[event.RunID] = event.Event.Run.Outcome.Type
		}
	}
	return streamed, answers
}

// committedAnswers counts a Run's durable assistant answers, each of which must
// be the completed text the Run produced.
func committedAnswers(t *testing.T, runID string, items []protocol.Item, want string) int {
	t.Helper()
	answers := 0
	for _, item := range items {
		if item.Type != protocol.ItemTypeAgentMessage {
			continue
		}
		answers++
		if item.Status != protocol.ItemStatusCompleted || len(item.Content) != 1 || item.Content[0].Text != want {
			t.Fatalf("Run %s lost its committed answer: %+v", runID, item)
		}
	}
	return answers
}

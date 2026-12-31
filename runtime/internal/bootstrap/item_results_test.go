package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestToolResultPagesCountExecutionsOnceAcrossForks(t *testing.T) {
	work := t.TempDir()
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := &readEvidenceScript{steps: []readEvidenceStep{
		{call: chat.ToolCall{ID: "first", Name: "read", Arguments: `{"path":"one"}`}},
		{call: chat.ToolCall{ID: "second", Name: "read", Arguments: `{"path":"two"}`}},
	}}
	_, r, _, _ := newSessionStateE2ERuntime(t, script)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, work),
	}}, fixtureCommandKey("original")).(*protocol.SessionInfo)
	run := r.runText(session.ID, "read both files", fixtureCommandKey("read"))
	var calls []protocol.Item
	for _, item := range script.finishedItems(t, r, run) {
		if item.Body.Tool != nil {
			calls = append(calls, item)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("want two file reads, got %d", len(calls))
	}
	preview := reviewFork(t, r.Endpoint(), session.ID, run, "copy", false)
	fork := r.must("history.fork", protocol.Confirmation{Preview: preview.Preview}, fixtureCommandKey("copy")).(*protocol.Forked)
	copied := r.must(delivery.ItemsList, protocol.ListItemsRequest{
		SessionKey: fork.Session.Key(), Kind: []protocol.ItemKind{protocol.ItemTool},
	}, "").(*protocol.ItemPage)
	if len(copied.Data) != len(calls) {
		t.Fatalf("fork retained %d of %d tool calls", len(copied.Data), len(calls))
	}
	results := func(in protocol.ListResultsRequest) *protocol.Page[protocol.ResultRecord] {
		t.Helper()
		in.Tool = *calls[0].Body.Tool
		return r.must(delivery.ItemsResults, in, "").(*protocol.Page[protocol.ResultRecord])
	}
	page := results(protocol.ListResultsRequest{SessionID: fork.Session.ID, HistoryID: fork.Session.HistoryID})
	if len(page.Data) != 0 || page.NextCursor != "" {
		t.Fatalf("copied history produced tool results: %+v", page)
	}
	check := func(order protocol.ItemOrder, first, second string) {
		t.Helper()
		in := protocol.ListResultsRequest{PageQuery: protocol.PageQuery{Limit: new(1)}, Order: order}
		page := results(in)
		if len(page.Data) != 1 || page.Data[0].SessionID != session.ID || page.Data[0].ItemID != first || page.NextCursor == "" {
			t.Fatalf("%s first page = %+v, want %s and a continuation", order, page, first)
		}
		in.Cursor = page.NextCursor
		page = results(in)
		if len(page.Data) != 1 || page.Data[0].SessionID != session.ID || page.Data[0].ItemID != second || page.NextCursor != "" {
			t.Fatalf("%s last page = %+v, want only %s", order, page, second)
		}
	}
	check(protocol.ItemOrderAsc, calls[0].ID, calls[1].ID)
	check(protocol.ItemOrderDesc, calls[1].ID, calls[0].ID)
}

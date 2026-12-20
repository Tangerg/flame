package bootstrap

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestSessionSnapshotReopensHistoryWithinAnItemWindow(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("FLAME_HOME", workspace)
	const turns = 5
	gate, release := context.WithCancel(t.Context())
	defer release()
	model := &materialWindowModel{
		reply: newReplyStub(strings.Repeat("history ", 512)), holding: make(chan struct{}), release: gate.Done(),
	}
	host, api, _ := openProtocolRuntime(t, model)
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "Long session",
	})
	if err != nil {
		t.Fatal(err)
	}
	start := func(turn int) (*protocol.Started, *sessionObservation) {
		t.Helper()
		started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: fmt.Sprintf("Round %d", turn)}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return started, events
	}
	var completedRuns []string
	for turn := range turns {
		started, events := start(turn + 1)
		awaitBoundary(t, events, "long session turn")
		completedRuns = append(completedRuns, started.RunID)
	}
	client := connectRuntimeHTTP(t, host, api, 16<<10)
	const itemBudget = 8 << 10
	window := protocol.ItemReadWindow{ItemBytes: new(itemBudget)}
	read := protocol.GetSessionSnapshotRequest{SessionID: session.ID, IncludeChildren: new(false), ItemReadWindow: window}
	snapshot, err := client.GetSessionSnapshot(t.Context(), read, protocol.CallOptions{})
	if err != nil {
		t.Fatalf("reopen long session: %v", err)
	}
	if snapshot.Info.ID != session.ID || len(snapshot.Items.Data) == 0 || snapshot.Items.Data[0].RunID != completedRuns[turns-1] {
		t.Fatalf("reopened tail omitted the most recent Run: %+v", snapshot.Info)
	}
	if snapshot.Items.NextCursor == "" {
		t.Fatal("recent items did not provide a continuation for older history")
	}
	if slices.ContainsFunc(snapshot.Items.Data, func(item protocol.Item) bool { return item.RunID == completedRuns[0] }) {
		t.Fatal("initial snapshot included an older Run outside its history window")
	}
	model.holdNext.Store(true)
	newer, original := start(turns + 1)
	waitForSignal(t, model.holding, "live model call before snapshot attachment")
	meta, _ := delivery.RequestMetaFrom(ctx)
	watching, cancel := context.WithCancel(ctx)
	defer cancel()
	attached, stream, err := client.WatchSession(watching, protocol.WatchSessionRequest{GetSessionSnapshotRequest: read}, protocol.SubscriptionOptions{RequestMeta: meta})
	if err != nil || attached.View == nil || attached.View.Items.NextCursor == "" {
		t.Fatalf("attach to the Run with a bounded snapshot: %v", err)
	}
	seen := make(map[string]struct{}, turns*2+1)
	for _, item := range attached.View.Items.Data {
		seen[item.ID] = struct{}{}
	}
	if _, found := seen[newer.UserItemID]; !found {
		t.Fatal("live snapshot omitted the Run's committed opening Item")
	}
	live := &sessionObservation{view: attached.View, changes: stream, cancel: cancel, rootID: newer.RunID}
	release()
	var openedOldestRun bool
	for before := attached.View.Items.NextCursor; before != ""; {
		page, err := client.ListItems(t.Context(), protocol.ListItemsRequest{SessionKey: session.Key(), IncludeChildren: new(false),
			Order: protocol.ItemOrderDesc, ItemReadWindow: window, PageQuery: protocol.PageQuery{Cursor: before},
		}, protocol.CallOptions{})
		if err != nil {
			t.Fatalf("read earlier Session items: %v", err)
		}
		for _, item := range page.Data {
			if _, repeated := seen[item.ID]; repeated || item.RunID == newer.RunID {
				t.Fatalf("history continuation repeated an Item or crossed its live boundary: %s", item.ID)
			}
			if item.SessionKey != session.Key() || item.Ordinal == "" || item.Revision == "" || item.RunID == "" {
				t.Fatalf("history page omitted identity for Item %s", item.ID)
			}
			if item.RunID == completedRuns[0] {
				openedOldestRun = true
			}
			seen[item.ID] = struct{}{}
		}
		before = page.NextCursor
	}
	if len(seen) != turns*2+1 || !openedOldestRun {
		t.Fatalf("history continuation yielded %d Items with oldest Run %t, want %d Items through oldest Run", len(seen), openedOldestRun, turns*2+1)
	}
	awaitBoundary(t, original, "original live observation")
	var liveMessages int
	for _, completed := range awaitBoundary(t, live, "bounded snapshot observation").Items {
		if completed.Kind == protocol.ItemAssistant && completed.State == protocol.ItemSettled && completed.RunID == newer.RunID {
			if _, duplicate := seen[completed.ID]; duplicate {
				t.Fatalf("live completion crossed the captured transcript boundary: %s", completed.ID)
			}
			liveMessages++
		}
	}
	if liveMessages != 1 {
		t.Fatalf("attached stream delivered %d assistant completions, want one", liveMessages)
	}
	current, err := client.GetSessionSnapshot(t.Context(), read, protocol.CallOptions{})
	if err != nil || len(current.Items.Data) == 0 || current.Items.Data[0].RunID != newer.RunID {
		t.Fatalf("current snapshot did not incorporate the later completion: %v", err)
	}
}

type materialWindowModel struct {
	reply    *replyStub
	holdNext atomic.Bool
	holding  chan struct{}
	release  <-chan struct{}
}

func (m *materialWindowModel) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	if m.holdNext.Swap(false) {
		close(m.holding)
		select {
		case <-m.release:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
	return m.reply.Call(ctx, request)
}

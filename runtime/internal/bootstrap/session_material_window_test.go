package bootstrap

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	runtimeclient "github.com/Tangerg/flame/packages/go-sdk/client"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runevent"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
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
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: workspace}, Title: "Long session",
	})
	if err != nil {
		t.Fatal(err)
	}
	start := func(turn int) (*protocol.StartRunResponse, <-chan runEventCollection) {
		t.Helper()
		started, events, err := api.StartRun(ctx, protocol.StartRunRequest{
			SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: fmt.Sprintf("Round %d", turn)}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return started, collectRunEvents(events)
	}
	var latest string
	for turn := range turns {
		started, events := start(turn + 1)
		waitForRunEvents(t, events, "long session turn")
		latest = started.RunID
	}
	rpc, err := runtimehttp.NewRPCHandler(host.Endpoint())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(rpc)
	t.Cleanup(server.Close)
	client, err := runtimeclient.Connect(t.Context(), runtimeclient.RemoteConfig{
		Endpoint: server.URL, MaxMessageBytes: 16 << 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const itemBudget = 8 << 10
	window := protocol.ItemReadWindow{ItemByteLimit: new(itemBudget)}
	read := protocol.GetSessionSnapshotRequest{SessionID: session.ID, ItemReadWindow: window}
	snapshot, err := client.GetSessionSnapshot(t.Context(), read, protocol.CallOptions{})
	if err != nil {
		t.Fatalf("reopen long session: %v", err)
	}
	if snapshot.Session.ID != session.ID || len(snapshot.Items) == 0 || snapshot.Items[len(snapshot.Items)-1].RunID != latest {
		t.Fatalf("reopened tail omitted the most recent Run: %+v", snapshot.Session)
	}
	if snapshot.BeforeItems == "" {
		t.Fatal("recent items did not provide a continuation for older history")
	}
	seen := make(map[string]struct{}, turns*2)
	for _, item := range snapshot.Items {
		seen[item.ID] = struct{}{}
	}
	model.holdNext.Store(true)
	newer, original := start(turns + 1)
	waitForSignal(t, model.holding, "live model call before snapshot attachment")
	meta, _ := delivery.RequestMetaFrom(ctx)
	attached, stream, err := client.SubscribeRun(ctx, protocol.SubscribeRunRequest{
		RunID: newer.RunID, SegmentID: newer.SegmentID, Snapshot: &window,
	}, protocol.RunSubscriptionOptions{RequestMeta: meta})
	if err != nil || attached.Snapshot == nil || attached.Snapshot.BeforeItems == "" {
		t.Fatalf("attach to the Run with a bounded snapshot: %v", err)
	}
	live := collectRunEvents(stream)
	release()
	for before := snapshot.BeforeItems; before != ""; {
		page, err := client.ListItems(t.Context(), protocol.ListItemsRequest{
			Scope: protocol.ItemListScope{Type: protocol.ItemScopeSession, SessionID: session.ID},
			Order: protocol.ItemOrderDesc, ItemReadWindow: window, PageQuery: protocol.PageQuery{Cursor: before},
		}, protocol.CallOptions{})
		if err != nil {
			t.Fatalf("read earlier Session items: %v", err)
		}
		for _, item := range page.Data {
			if _, repeated := seen[item.ID]; repeated || item.RunID == newer.RunID {
				t.Fatalf("history continuation repeated an Item or crossed its live boundary: %s", item.ID)
			}
			seen[item.ID] = struct{}{}
		}
		before = page.NextCursor
	}
	if len(seen) != turns*2 {
		t.Fatalf("history continuation yielded %d distinct Items, want %d", len(seen), turns*2)
	}
	waitForRunEvents(t, original, "original live observation")
	var liveMessages int
	for _, event := range waitForRunEvents(t, live, "bounded snapshot observation") {
		if completed := event.Event.Item; event.Event.Type == runevent.ItemCompleted && completed.Type == protocol.ItemTypeAgentMessage {
			if _, duplicate := seen[completed.ID]; duplicate || completed.RunID != newer.RunID {
				t.Fatalf("live completion crossed the captured transcript boundary: %s", completed.ID)
			}
			liveMessages++
		}
	}
	if liveMessages != 1 {
		t.Fatalf("attached stream delivered %d assistant completions, want one", liveMessages)
	}
	current, err := client.GetSessionSnapshot(t.Context(), read, protocol.CallOptions{})
	if err != nil || len(current.Items) == 0 || current.Items[len(current.Items)-1].RunID != newer.RunID {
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

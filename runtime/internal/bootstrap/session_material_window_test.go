package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestHistoryPageStopsBeforeAnUnreadableEarlierItem(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	ctx := t.Context()
	_, api, _ := openProtocolRuntime(t, newReplyStub("Latest reply"))
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "Reopen history"},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Opening"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "completed reply")
	execRuntimeSQL(t, home, `UPDATE session_inputs SET blocks='[]'`)

	request := protocol.ListItemsRequest{SessionKey: session.Key(), ItemReadWindow: protocol.ItemReadWindow{ItemBytes: new(1)}}
	page, err := api.query[*protocol.ItemPage](ctx, "items.list", request)
	if err != nil || len(page.Data) != 1 || page.Data[0].Kind != protocol.ItemAssistant || page.NextCursor == "" {
		t.Fatalf("reopen the latest reply: %+v, %v", page, err)
	}
	request.Cursor = page.NextCursor
	if _, err := api.query[*protocol.ItemPage](ctx, "items.list", request); !errors.Is(err, protocol.ErrInternal) {
		t.Fatalf("read the damaged opening: %v", err)
	}
}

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
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "Long session",
	}})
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
	client := connectRuntimeHTTP(t, host, 16<<10)
	const itemBudget = 8 << 10
	window := protocol.ItemReadWindow{ItemBytes: new(itemBudget)}
	read := protocol.GetSessionSnapshotRequest{SessionID: session.ID, IncludeChildren: new(false), ItemReadWindow: window}
	snapshot, err := client.GetSessionSnapshot(t.Context(), read)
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
	target := protocol.GetSessionSnapshotRequest{SessionID: session.ID, RootRunID: completedRuns[0], ItemLimit: new(1)}
	first, err := client.GetSessionSnapshot(ctx, target)
	if err != nil || len(first.Items.Data) != 1 || first.Items.Data[0].RunID != target.RootRunID || first.Items.NextCursor == "" {
		t.Fatalf("reopen first Run: %+v, %v", first, err)
	}
	previous := protocol.ListItemsRequest{SessionKey: session.Key(), Order: protocol.ItemOrderDesc, PageQuery: protocol.PageQuery{Cursor: first.Items.NextCursor}}
	if _, err := client.ListItems(ctx, previous); !errors.Is(err, protocol.ErrCursorInvalid) {
		t.Fatalf("a Run cursor continued the whole Session: %v", err)
	}
	previous.RunID = target.RootRunID
	opening, err := client.ListItems(ctx, previous)
	if err != nil || len(opening.Data) != 1 || opening.NextCursor != "" || opening.Data[0].RunID != target.RootRunID || opening.Data[0].Kind != protocol.ItemUser {
		t.Fatalf("opening of the selected Run: %+v, %v", opening, err)
	}

	earliest := protocol.PageQuery{Limit: new(1)}
	history := protocol.ListItemsRequest{SessionKey: session.Key(), Kind: []protocol.ItemKind{protocol.ItemUser}, Order: protocol.ItemOrderAsc, PageQuery: earliest}
	initialItems, err := client.ListItems(ctx, history)
	if err != nil || len(initialItems.Data) != 1 || initialItems.NextCursor == "" {
		t.Fatalf("read first user item: %+v, %v", initialItems, err)
	}
	recent := history
	recent.AfterOrdinal = initialItems.Data[0].Ordinal
	recent.Order = protocol.ItemOrderDesc
	recent.Limit = new(turns - 2)
	tail, err := client.ListItems(ctx, recent)
	if err != nil || len(tail.Data) != turns-2 || tail.NextCursor == "" || tail.Data[0].RunID != completedRuns[turns-1] {
		t.Fatalf("open the newer messages: %+v, %v", tail, err)
	}
	recent.Cursor = tail.NextCursor
	previousMessages, err := client.ListItems(ctx, recent)
	if err != nil || len(previousMessages.Data) != 1 || previousMessages.Data[0].RunID != completedRuns[1] || previousMessages.NextCursor != "" {
		t.Fatalf("history crossed its lower bound: %+v, %v", previousMessages, err)
	}
	recent.AfterOrdinal = ""
	if _, err := client.ListItems(ctx, recent); !errors.Is(err, protocol.ErrCursorInvalid) {
		t.Fatalf("continued a cursor without its lower bound: %v", err)
	}

	encoded, err := json.Marshal(initialItems.Data[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []int{len(encoded), len(encoded) - 1} {
		bounded := history
		bounded.PageQuery = protocol.PageQuery{}
		bounded.ItemBytes = new(budget)
		page, err := client.ListItems(ctx, bounded)
		if err != nil || len(page.Data) != 1 || page.Data[0].ID != initialItems.Data[0].ID || page.NextCursor == "" {
			t.Fatalf("read first user item within %d bytes: %+v, %v", budget, page, err)
		}
		if deferred := page.Data[0].Body.Type == protocol.BodyDeferred; deferred != (budget < len(encoded)) {
			t.Fatalf("item of %d bytes in a %d-byte window has body %s", len(encoded), budget, page.Data[0].Body.Type)
		}
	}
	model.holdNext.Store(true)
	newer, original := start(turns + 1)
	waitForSignal(t, model.holding, "live model call before snapshot attachment")

	history.PageQuery = protocol.PageQuery{Cursor: initialItems.NextCursor, Limit: new(turns - 1)}
	remainingItems, err := client.ListItems(ctx, history)
	if err != nil || len(remainingItems.Data) != turns-1 || remainingItems.NextCursor != "" {
		t.Fatalf("earlier history included a later opening: %+v, %v", remainingItems, err)
	}
	for index, item := range remainingItems.Data {
		if item.RunID != completedRuns[index+1] {
			t.Fatalf("earlier history repeated or skipped an opening at %d", index)
		}
	}

	watching, cancel := context.WithCancel(ctx)
	defer cancel()
	attached, stream, err := client.WatchSession(watching, protocol.WatchSessionRequest{GetSessionSnapshotRequest: read})
	if err != nil || attached.Items.NextCursor == "" {
		t.Fatalf("attach to the Run with a bounded snapshot: %v", err)
	}
	seen := make(map[string]struct{}, turns*2+1)
	for _, item := range attached.Items.Data {
		seen[item.ID] = struct{}{}
	}
	if _, found := seen[newer.UserItemID]; !found {
		t.Fatal("live snapshot omitted the Run's committed opening Item")
	}
	live := &sessionObservation{view: attached, changes: stream, cancel: cancel, rootID: newer.RunID}
	release()
	var openedOldestRun bool
	var earlier []protocol.ItemPage
	for before := attached.Items.NextCursor; before != ""; {
		page, err := client.ListItems(t.Context(), protocol.ListItemsRequest{SessionKey: session.Key(), IncludeChildren: new(false),
			Order: protocol.ItemOrderDesc, ItemReadWindow: window, PageQuery: protocol.PageQuery{Cursor: before},
		})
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
		earlier = append(earlier, *page)
		before = page.NextCursor
	}
	if len(seen) != turns*2+1 || !openedOldestRun {
		t.Fatalf("history continuation yielded %d Items with oldest Run %t, want %d Items through oldest Run", len(seen), openedOldestRun, turns*2+1)
	}
	awaitBoundary(t, original, "original live observation")
	settled := awaitBoundary(t, live, "bounded snapshot observation")
	var liveMessages int
	for _, completed := range settled.Items.Data {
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
	full := settled.Extend(earlier...).Items
	if full.NextCursor != "" || len(full.Data) != len(seen)+liveMessages || len(full.Runs) != turns+1 {
		t.Fatalf("reassembled history has %d items, %d runs and cursor %q", len(full.Data), len(full.Runs), full.NextCursor)
	}
	for i := 1; i < len(full.Data); i++ {
		if protocol.CompareItems(full.Data[i-1], full.Data[i]) <= 0 {
			t.Fatalf("history repeated or reversed items %s and %s", full.Data[i-1].ID, full.Data[i].ID)
		}
	}
	for _, id := range append(completedRuns, newer.RunID) {
		if !slices.ContainsFunc(full.Runs, func(r protocol.Run) bool { return r.ID == id && r.Status == protocol.RunStatusFinished }) {
			t.Fatalf("reassembled history lost the completion of %s", id)
		}
	}
	current, err := client.GetSessionSnapshot(t.Context(), read)
	if err != nil || len(current.Items.Data) == 0 || current.Items.Data[0].RunID != newer.RunID {
		t.Fatalf("current snapshot did not incorporate the later completion: %v", err)
	}
}

func TestSessionSnapshotKeepsQueuedInputsWithTheirRun(t *testing.T) {
	ctx := t.Context()
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	gate, release := context.WithCancel(ctx)
	defer release()
	model := &materialWindowModel{reply: newReplyStub("answer"), holding: make(chan struct{}), release: gate.Done()}
	host, api, _ := openProtocolRuntime(t, model)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	start := func(text string) (*protocol.Started, *sessionObservation) {
		t.Helper()
		run, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: text}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return run, events
	}
	earlier, events := start("first")
	awaitBoundary(t, events, "earlier turn")
	model.holdNext.Store(true)
	active, events := start("next")
	waitForSignal(t, model.holding, "live model call")
	endpoint := host.Endpoint()
	upload := protocol.Upload{Scope: endpoint.Scope(ctx), Key: fixtureCommandKey("queued-photo"), Purpose: protocol.ContentAttachment, MediaType: "image/png", Data: []byte("photo")}
	staged, _, err := endpoint.StageContent(ctx, upload, upload.Key, nil)
	if err != nil {
		t.Fatal(err)
	}
	steer := steerRequest(t, ctx, api, session.Key(), active.RunID, []protocol.InputBlock{
		{Kind: protocol.InputText, Text: "use the new context"},
		{Kind: protocol.InputImage, Ref: staged.Value.Ref, SHA256: staged.Value.SHA256, Alt: "photo"},
	})
	queued, err := api.command[*protocol.Delivery](ctx, "runs.steer", steer)
	if err != nil {
		t.Fatal(err)
	}
	read := func(root string) *protocol.SessionView {
		t.Helper()
		view, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID, RootRunID: root})
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	inputs := read(active.RunID).Items.Inputs
	if len(inputs) != 1 || inputs[0].Delivery.UserItemID != queued.UserItemID {
		t.Fatalf("active tree lost the queued input %s: %+v", queued.UserItemID, inputs)
	}
	if len(inputs[0].Blocks) != 2 || inputs[0].Blocks[1].Content == nil {
		t.Fatalf("queued attachment missing: %+v", inputs[0].Blocks)
	}
	ref := inputs[0].Blocks[1].Content.Ref
	checkPhoto := func() {
		t.Helper()
		photo, err := endpoint.ReadContent(ctx, ref)
		if err != nil || string(photo.Data) != "photo" {
			t.Fatalf("read queued photo: %q, %v", photo.Data, err)
		}
	}
	checkPhoto()
	previous := read(earlier.RunID)
	if previous.Info.ActiveRootID != active.RunID || len(previous.Items.Inputs) != 0 {
		t.Errorf("earlier tree shows active root %q and %d unrelated inputs", previous.Info.ActiveRootID, len(previous.Items.Inputs))
	}
	release()
	awaitBoundary(t, events, "steered turn")
	checkPhoto()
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

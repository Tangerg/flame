package bootstrap

import (
	"context"
	"encoding/json/v2"
	"errors"
	"iter"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
)

func TestSessionPreviewKeepsTheFirstTextBlockContiguous(t *testing.T) {
	t.Setenv("FLAME_HOME", t.TempDir())
	// Model parts can interleave. A client appends the preview to the first
	// block and cannot retract bytes belonging to a later one.
	model := citedMediaStream{chat.NewReasoningDelta("private", nil)}
	var first strings.Builder
	for index := range 2048 {
		if index == 1024 {
			other := chat.NewTextDelta("second block")
			other.Index = 2
			model = append(model, other)
		}
		part := chat.NewTextDelta("行" + strconv.Itoa(index) + "\n")
		part.Index = 1
		first.WriteString(part.Text)
		model = append(model, part)
	}
	_, api, _ := openProtocolRuntime(t, model)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, t.TempDir())},
	})
	if err != nil {
		t.Fatal(err)
	}
	window := protocol.WatchSessionRequest{GetSessionSnapshotRequest: protocol.GetSessionSnapshotRequest{SessionID: session.ID}}
	view, updates, err := api.subscribe[*protocol.SessionView, protocol.SessionEvent](ctx, "sessions.watch", window)
	if err != nil {
		t.Fatal(err)
	}
	started, err := api.command[*protocol.Started](ctx, "runs.start", protocol.StartRunRequest{
		Target: existingTarget(&view.Info),
		Input:  []protocol.InputBlock{{Kind: protocol.InputText, Text: "show two blocks"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var preview strings.Builder
	var itemID string
	var settled, completed bool
	for event, err := range updates {
		if err != nil {
			t.Fatal(err)
		}
		if part := event.Preview; part != nil && part.RunID == started.RunID {
			if part.Offset != strconv.Itoa(preview.Len()) || !strings.HasPrefix(first.String()[preview.Len():], part.Text) {
				t.Fatalf("preview diverged from the first answer block at byte %d", preview.Len())
			}
			itemID = part.ItemID
			preview.WriteString(part.Text)
		}
		if end := event.PreviewEnd; end != nil && end.ItemID == itemID {
			if end.Reason != protocol.PreviewSettled {
				t.Fatalf("preview ended with %s", end.Reason)
			}
			settled = true
		}
		if change := event.Change; change != nil && change.Info.LastRootID() == started.RunID {
			if change.Info.LastRoot.Outcome.Kind != runoutcome.Completed {
				t.Fatalf("interleaved text run ended with %s", change.Info.LastRoot.Outcome.Kind)
			}
			completed = true
		}
		if settled && completed {
			break
		}
	}
	if !settled || !completed {
		t.Fatalf("session observation ended with preview settled=%t, run completed=%t", settled, completed)
	}
	snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	ix := slices.IndexFunc(snapshot.Items.Data, func(item protocol.Item) bool { return item.ID == itemID })
	if ix < 0 {
		t.Fatal("missing committed preview item")
	}
	blocks := snapshot.Items.Data[ix].Body.Blocks
	if len(blocks) != 2 || blocks[0].Text != first.String() || blocks[1].Text != "second block" || preview.String() != blocks[0].Text {
		t.Fatalf("got %d preview bytes, want %d bytes and two intact blocks", preview.Len(), first.Len())
	}

	window.RootRunID = started.RunID
	previous, changes, err := api.subscribe[*protocol.SessionView, protocol.SessionEvent](ctx, "sessions.watch", window)
	if err != nil {
		t.Fatal(err)
	}
	later, err := api.command[*protocol.Started](ctx, "runs.start", protocol.StartRunRequest{
		Target: existingTarget(&previous.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "another answer"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for event, err := range changes {
		if err != nil {
			t.Fatal(err)
		}
		if event.Preview != nil || event.PreviewEnd != nil {
			t.Fatal("a later Run sent a preview to the earlier tree")
		}
		if change := event.Change; change != nil {
			if len(change.Items) > 0 {
				t.Fatalf("earlier history received an Item from %s", change.Items[0].RunID)
			}
			if change.Info.LastRootID() == later.RunID {
				return
			}
		}
	}
	t.Fatal("a history filter hid the Session's latest activity")
}

func TestSessionReopensCitedTextAlongsideInlineAndReferencedMedia(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FLAME_HOME", dir)
	citations := []content.Citation{
		{Source: content.CitationSource{Kind: content.CitationSourceURI, Value: "https://example.org/paper"}, Title: "Paper", Quote: "quoted evidence"},
		{Source: content.CitationSource{Kind: content.CitationSourceReference, Value: "file-21"}, Title: "Appendix"},
	}
	inline, err := media.NewBytes("image/png", []byte("image"))
	if err != nil {
		t.Fatal(err)
	}
	referenced, err := media.NewURI("image/png", "https://example.invalid/image.png")
	if err != nil {
		t.Fatal(err)
	}
	indexed := func(index int, delta chat.PartDelta) chat.PartDelta {
		delta.Index = index
		return delta
	}
	model := citedMediaStream{
		chat.NewReasoningDelta("private observation", nil),
		indexed(1, chat.NewTextDelta("A")), indexed(2, chat.NewTextDelta("B")), indexed(1, chat.NewTextDelta("C")),
		indexed(1, chat.NewCitationDelta(citations[0])), indexed(1, chat.NewCitationDelta(citations[1])),
		indexed(3, chat.NewMediaDelta(inline)), indexed(4, chat.NewMediaDelta(referenced)),
	}
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, dir)}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "show sources"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "cited media")
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	run, err := reader.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("reopened run outcome = %+v, %v", run.Run.Outcome, err)
	}
	snapshot, err := reader.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	ix := slices.IndexFunc(snapshot.Items.Data, func(item protocol.Item) bool { return item.Kind == protocol.ItemAssistant })
	if ix < 0 {
		t.Fatal("completed assistant message missing")
	}
	blocks := snapshot.Items.Data[ix].Body.Blocks
	if len(blocks) != 6 || blocks[0].Text != "AC" || blocks[1].Kind != protocol.BlockLink || blocks[1].URL != citations[0].Source.Value || blocks[1].Label != "Paper" || blocks[2].Kind != protocol.BlockRestricted || blocks[3].Text != "B" || blocks[4].Kind != protocol.BlockImage || blocks[4].Content == nil || blocks[5].Kind != protocol.BlockLink || blocks[5].URL != referenced.Source.URI {
		t.Fatalf("reopened transcript = %+v", blocks)
	}
	image := blocks[4].Content
	value, err := reopened.Endpoint().ReadContent(ctx, image.Ref)
	if err != nil || image.SHA256 != protocol.ContentDigest([]byte("image")) || image.MediaType != "image/png" || string(value.Data) != "image" {
		t.Fatalf("reopened image: %+v, %v", image, err)
	}
	archive, err := reader.exportArchive(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, recorded := range archive.Runs {
		for i, raw := range recorded.Messages {
			var message chat.Message
			if err := json.Unmarshal(raw, &message); err != nil {
				t.Fatal(err)
			}
			if message.Role != chat.RoleAssistant {
				continue
			}
			if message.Text() != "ACB" || len(message.Parts) != 4 || !slices.Equal(message.Parts[0].Citations, citations) || message.Parts[3].Media.Source.URI != referenced.Source.URI {
				t.Fatal("archive did not preserve exactly the public assistant parts")
			}
			message.Parts = append(message.Parts, chat.NewReasoningPart("private observation", nil))
			recorded.Messages[i], err = json.Marshal(message)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := previewArchive(ctx, reopened.Endpoint(), *archive, ""); !errors.Is(err, protocol.ErrArchiveInvalid) {
				t.Fatalf("restore preview accepted a private reasoning part: %v", err)
			}
			return
		}
	}
	t.Fatal("native assistant message missing")
}

func TestSessionExportRefusesOpaqueReasoningState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FLAME_HOME", dir)
	reply := chat.NewTextDelta("public answer")
	reply.Index = 1
	_, api, _ := openProtocolRuntime(t, citedMediaStream{chat.NewReasoningDelta("", []byte("opaque provider state")), reply})
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, dir)}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "answer"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "provider replay state")
	run, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || run.Run.Outcome == nil || run.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run before the export = %+v, %v; want a completed one", run, err)
	}
	if _, err := api.exportArchive(ctx, session.ID); !errors.Is(err, protocol.ErrArchiveInvalid) {
		t.Fatalf("export of an assistant message requiring native replay: %v", err)
	}
}

type citedMediaStream []chat.PartDelta

func (m citedMediaStream) Call(ctx context.Context, req *chat.Request) (*chat.Response, error) {
	return chat.Collect(m.Stream(ctx, req))
}

func (m citedMediaStream) Stream(context.Context, *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return func(yield func(*chat.ResponseDelta, error) bool) {
		for _, delta := range m {
			if !yield(&chat.ResponseDelta{Parts: []chat.PartDelta{delta}}, nil) {
				return
			}
		}
		yield(&chat.ResponseDelta{FinishReason: chat.FinishReasonStop}, nil)
	}
}

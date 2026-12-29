package bootstrap

import (
	"context"
	"encoding/json/v2"
	"errors"
	"iter"
	"slices"
	"testing"

	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/content"
	"github.com/Tangerg/scope/core/media"
)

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
	for i, raw := range archive.Messages {
		var message chat.Message
		if err := json.Unmarshal(raw.Payload, &message); err != nil {
			t.Fatal(err)
		}
		if message.Role != chat.RoleAssistant {
			continue
		}
		if message.Text() != "ACB" || len(message.Parts) != 4 || !slices.Equal(message.Parts[0].Citations, citations) || message.Parts[3].Media.Source.URI != referenced.Source.URI {
			t.Fatal("archive did not preserve exactly the public assistant parts")
		}
		message.Parts = append(message.Parts, chat.NewReasoningPart("private observation", nil))
		archive.Messages[i].Payload, err = json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := previewArchive(ctx, reopened.Endpoint(), *archive, ""); !errors.Is(err, protocol.ErrArchiveInvalid) {
			t.Fatalf("restore preview accepted a private reasoning part: %v", err)
		}
		return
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

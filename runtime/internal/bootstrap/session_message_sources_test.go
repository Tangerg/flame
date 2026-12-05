package bootstrap

import (
	"context"
	"encoding/json/v2"
	"iter"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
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
		chat.NewTextDelta("A"), indexed(1, chat.NewTextDelta("B")), chat.NewTextDelta("C"),
		chat.NewCitationDelta(citations[0]), chat.NewCitationDelta(citations[1]),
		indexed(2, chat.NewMediaDelta(inline)), indexed(3, chat.NewMediaDelta(referenced)),
	}
	host, api := openProtocolRuntime(t, model)
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := protocolLifecycleContext(t.Context())
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{Workspace: &protocol.WorkspaceRef{Path: dir}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.StartRun(ctx, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "show sources"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range events {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, reader := openProtocolRuntime(t, newReplyStub("unused"))
	defer func() {
		if err := reopened.Close(); err != nil {
			t.Error(err)
		}
	}()
	run, err := reader.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil || run.Outcome == nil || run.Outcome.Type != runoutcome.Completed {
		t.Fatalf("reopened run outcome = %+v, %v", run.Outcome, err)
	}
	snapshot, err := reader.GetSessionSnapshot(ctx, protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	ix := slices.IndexFunc(snapshot.Items, func(item protocol.Item) bool { return item.Type == protocol.ItemTypeAgentMessage })
	if ix < 0 {
		t.Fatal("completed assistant message missing")
	}
	want := []protocol.ContentBlock{
		{InputBlock: protocol.InputBlock{Type: protocol.ContentBlockText, Text: "AC"}, Citations: citations},
		{InputBlock: protocol.InputBlock{Type: protocol.ContentBlockText, Text: "B"}},
		{InputBlock: protocol.InputBlock{Type: protocol.ContentBlockImage, Mime: "image/png", Data: "aW1hZ2U="}},
		{InputBlock: protocol.InputBlock{Type: protocol.ContentBlockReference, Label: "image/png", Text: referenced.Source.URI}},
	}
	if got := snapshot.Items[ix].Content; !slices.EqualFunc(got, want, protocol.ContentBlock.Equal) {
		t.Fatalf("reopened transcript = %+v", got)
	}
	archive, err := reader.ExportSession(ctx, protocol.ExportSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range archive.Artifact.Messages {
		var message chat.Message
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatal(err)
		}
		if message.Role != chat.RoleAssistant {
			continue
		}
		if message.Text() != "ACB" || len(message.Parts) != 4 || !slices.Equal(message.Parts[0].Citations, citations) || message.Parts[3].Media.Source.URI != referenced.Source.URI {
			t.Fatalf("native assistant message = %+v", message)
		}
		return
	}
	t.Fatal("native assistant message missing")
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

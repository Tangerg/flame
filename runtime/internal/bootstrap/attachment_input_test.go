package bootstrap

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/core/chat"
)

func TestUploadedInputReachesTheModelAndSurvivesRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	var mu sync.Mutex
	var seen []string
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		for _, message := range request.Messages {
			if message.Role != chat.RoleUser {
				continue
			}
			mu.Lock()
			for _, part := range message.Parts {
				if part.Media != nil {
					seen = append(seen, part.Media.Name, string(part.Media.Source.Bytes))
				} else {
					seen = append(seen, part.Text)
				}
			}
			mu.Unlock()
		}
		return completedTextResponse("done"), nil
	})}
	const payload = "Deck d1 revision r12, slide s4, element 7."
	ctx := delivery.WithRequestMeta(t.Context(), protocol.RequestMeta{})
	first, api, _ := openProtocolRuntime(t, model)
	client := connectRuntimeHTTP(t, first, api, 1<<20)
	upload, err := client.StageContent(ctx, protocol.Upload{Scope: first.Endpoint().StoreNamespace(), Key: "slide-description", Purpose: "attachment", Name: "slide.txt", MediaType: "text/plain", Data: []byte(payload)})
	if err != nil {
		t.Fatal(err)
	}
	input := []protocol.InputBlock{
		{Kind: protocol.InputText, Text: "Shorten this title."},
		{Kind: protocol.InputAttachment, Ref: upload.Value.Ref, SHA256: upload.Value.SHA256},
	}
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, api, home), Title: "reference"})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "referenced run")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	want := []string{input[0].Text, "slide.txt", payload}
	mu.Lock()
	received := slices.Clone(seen)
	mu.Unlock()
	if len(received) < len(want) || !slices.Equal(received[:len(want)], want) {
		t.Fatalf("model received %q, want %q", received, want)
	}

	second, api, _ := openProtocolRuntime(t, model)
	items, err := api.ListItems(ctx, protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(items.Data, func(item protocol.Item) bool { return item.Kind == protocol.ItemUser })
	if index < 0 || items.Data[index].ID != started.UserItemID {
		t.Fatalf("restored items = %+v", items.Data)
	}
	blocks := items.Data[index].Body.Blocks
	if len(blocks) != 2 || blocks[0].Text != input[0].Text || blocks[1].Kind != protocol.BlockAttachment || blocks[1].Content == nil {
		t.Fatalf("restored input=%+v", blocks)
	}
	ref := blocks[1].Content
	if ref.Ref == upload.Value.Ref || ref.SHA256 != upload.Value.SHA256 || ref.Name != "slide.txt" {
		t.Fatalf("attachment did not transfer to session history: %+v", ref)
	}
	reopened := connectRuntimeHTTP(t, second, api, 1<<20)
	data, err := reopened.ReadContent(ctx, ref.Ref)
	if err != nil || string(data) != payload {
		t.Fatalf("download after restart: %q,%v", data, err)
	}
}

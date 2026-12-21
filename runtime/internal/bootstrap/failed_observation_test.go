package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"iter"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestFailedStreamObservationSurvivesRuntimeRestart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	cfg := protocolRuntimeConfig(t, stores, incompleteObservationModel{})
	cfg.modelProviders = observationResolver{modelProviderAdapters: cfg.modelProviders}
	host, api := buildProtocolRuntime(t, cfg, home)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "fail after visible output"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	view := awaitBoundary(t, events, "provider failure")
	if err := protocol.ValidateWireTree(view); err != nil {
		t.Fatal(err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	_, reader, _ := openProtocolRuntime(t, newReplyStub("unused"))
	current, err := reader.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || current.Run.Outcome == nil || current.Run.Outcome.Kind != runoutcome.Failed {
		t.Fatalf("reopened run=%+v error=%v", current, err)
	}
	items, err := reader.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: session.Key(), Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	visible := 0
	for _, item := range items.Data {
		if err := protocol.ValidateWireTree(item); err != nil {
			t.Fatal(err)
		}
		switch item.Kind {
		case protocol.ItemAssistant:
			visible++
			if item.State != protocol.ItemFailed || len(item.Body.Blocks) != 1 || item.Body.Blocks[0].Text != strings.Repeat("prefix ", 2048)+"ACBdenied" {
				t.Fatalf("lost text observation: %+v", item)
			}
		case protocol.ItemTool:
			t.Fatal("partial tool call became an executable transcript item")
		}
	}
	encoded, err := json.Marshal(items)
	if err != nil || strings.Contains(string(encoded), "beforeafterlater") {
		t.Fatalf("list published private reasoning or was invalid: %v", err)
	}
	if visible != 1 {
		t.Fatalf("visible incomplete items=%d", visible)
	}
	calls, err := reader.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: started.SessionKey, RunID: started.RunID})
	if err != nil || len(calls.Data) != 1 || calls.Data[0].State != protocol.ModelInvocationFailed {
		t.Fatalf("failed invocation=%+v error=%v", calls, err)
	}
}

type incompleteObservationModel struct{}

func (incompleteObservationModel) Call(context.Context, *chat.Request) (*chat.Response, error) {
	return nil, errors.New("expected streaming")
}

func (incompleteObservationModel) Stream(context.Context, *chat.Request) iter.Seq2[*chat.ResponseDelta, error] {
	return func(yield func(*chat.ResponseDelta, error) bool) {
		const (
			reasoningPartIndex = iota
			textPartIndex
			toolCallPartIndex
		)
		before := chat.NewReasoningDelta("before", nil)
		before.Index = reasoningPartIndex
		text := chat.NewTextDelta("prefix ")
		text.Index = textPartIndex
		after := chat.NewReasoningDelta("after", nil)
		after.Index = reasoningPartIndex
		toolCall := chat.NewToolCallDelta(chat.ToolCallDelta{ID: "unfinished", Name: "shell", Arguments: `{"command":`})
		toolCall.Index = toolCallPartIndex
		if !yield(&chat.ResponseDelta{Parts: []chat.PartDelta{before}}, nil) {
			return
		}
		for range 2048 {
			if !yield(&chat.ResponseDelta{Parts: []chat.PartDelta{text}}, nil) {
				return
			}
		}
		a, b, c, refusal := chat.NewTextDelta("A"), chat.NewTextDelta("B"), chat.NewTextDelta("C"), chat.NewRefusalDelta("denied")
		a.Index, b.Index, c.Index, refusal.Index = 3, 4, 3, 5
		later := chat.NewReasoningDelta("later", nil)
		later.Index = 6
		if !yield(&chat.ResponseDelta{Parts: []chat.PartDelta{a, b, refusal, later, c, after, toolCall}}, nil) {
			return
		}
		yield(nil, errors.New("provider stream interrupted"))
	}
}

type observationResolver struct{ modelProviderAdapters }

func (observationResolver) OpenChat(context.Context, flamemodel.Selection, provider.Provider) (modeladapter.ResolvedChat, error) {
	return testsupport.OfflineChat(incompleteObservationModel{}, nil, nil, testsupport.Unpriced())
}

func (r observationResolver) RestoreChat(ctx context.Context, selection flamemodel.Selection, _ *modeladapter.ProviderCapture) (modeladapter.ResolvedChat, error) {
	return r.OpenChat(ctx, selection, provider.Provider{})
}

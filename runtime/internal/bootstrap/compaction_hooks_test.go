package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestRuntimeStopsRequiredCompactionWhenHookConfigurationCannotBeRead(t *testing.T) {
	longRun := &longContextModel{}
	opening := make(chan struct{})
	released := make(chan struct{})
	release := sync.OnceFunc(func() { close(released) })
	var first sync.Once
	model := delegateRestartModel{chat.ModelFunc(func(ctx context.Context, request *chat.Request) (*chat.Response, error) {
		if !isCompactionRequest(request) {
			first.Do(func() {
				close(opening)
				select {
				case <-released:
				case <-ctx.Done():
				}
			})
		}
		response, err := longRun.Call(ctx, request)
		if err == nil && response.Message != nil {
			for index := range response.Message.Parts {
				if call := response.Message.Parts[index].ToolCall; call != nil {
					call.Name = "unavailable"
				}
			}
		}
		return response, err
	})}
	stores, runtime, ctx, home := newSessionStateE2ERuntime(t, model)
	api := runtime.api
	activateHookProvider(t, api)
	t.Cleanup(release)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "compaction hook configuration failure",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Continue the long tool loop."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	events := sequence
	select {
	case <-opening:
	case <-time.After(lifecycleWaitBudget(t)):
		t.Fatal("opening model call did not arrive")
	}
	if err := os.MkdirAll(filepath.Join(home, ".flame"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".flame", "hooks.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	release()
	awaitBoundary(t, events, "compaction hook configuration failure")
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Lost ||
		finished.Run.Outcome.LossReason != protocol.LossUnresolvedEffects ||
		len(finished.Run.Outcome.Unresolved) != 1 || finished.Run.Outcome.Unresolved[0].Problem == nil || !strings.Contains(finished.Run.Outcome.Unresolved[0].Problem.Message, "hooks") {
		t.Fatalf("unreadable compaction policy did not stop the Run: %+v", finished.Run.Outcome)
	}
	_, summaries, _, _ := longRun.Snapshot()
	if summaries != 0 {
		t.Fatalf("summary model calls = %d, want none before hook policy is known", summaries)
	}
	history, err := stores.Conversations.Read(ctx, testsupport.MustSessionID(session.ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range history {
		if strings.HasPrefix(message.Text(), "[Earlier conversation summary]") {
			t.Fatal("unreadable hook policy allowed a durable conversation rewrite")
		}
	}
}

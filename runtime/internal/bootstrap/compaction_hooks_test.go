package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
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
		if err == nil && response.Output != nil && response.Output.Message != nil {
			for index := range response.Output.Message.Parts {
				if call := response.Output.Message.Parts[index].ToolCall; call != nil {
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
	session, err := api.CreateSession(ctx, protocol.CreateSessionRequest{
		Workspace: &protocol.WorkspaceRef{Path: home}, Title: "compaction hook configuration failure",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, sequence, err := api.StartRun(ctx, protocol.StartRunRequest{
		SessionID: session.ID,
		Input:     []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Continue the long tool loop."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	events := collectRunEvents(sequence)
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
	waitForRunEvents(t, events, "compaction hook configuration failure")
	finished, err := api.GetRun(ctx, protocol.GetRunRequest{RunID: started.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Lost ||
		finished.Outcome.Loss == nil || finished.Outcome.Loss.Reason != protocol.LossUnresolvedEffects ||
		len(finished.Outcome.UnresolvedEffects) != 1 || !strings.Contains(finished.Outcome.UnresolvedEffects[0].Detail, "hooks") {
		t.Fatalf("unreadable compaction policy did not stop the Run: %+v", finished.Outcome)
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

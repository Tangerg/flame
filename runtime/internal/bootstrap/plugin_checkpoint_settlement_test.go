package bootstrap

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	framehost "github.com/Tangerg/frame/runtime/host"
	"github.com/Tangerg/scope/core/chat"
)

func TestPluginCheckpointSettlesWhenItsCallerCancels(t *testing.T) {
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		return nextScriptedCall(request, "Saved.", chat.ToolCall{
			ID: "save", Name: "memory_add", Arguments: `{"scope":"user","content":"Use short titles."}`,
		})
	})}
	var interrupted atomic.Bool
	commit := cfg.stores.CommitPluginReferences
	cfg.stores.CommitPluginReferences = func(ctx context.Context, host framehost.Host, id string, checkpoint runs.ExecutorCheckpoint, apply func(context.Context) error) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		return commit(ctx, host, id, checkpoint, func(ctx context.Context) error {
			if len(checkpoint.Plugins) > 0 && interrupted.CompareAndSwap(false, true) {
				cancel()
			}
			return apply(ctx)
		})
	}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	r.awaitTool(installed.ID, "memory_add")
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Finish an admitted checkpoint"}}, fixtureCommandKey("checkpoint-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Remember to use short titles.", fixtureCommandKey("checkpoint-run"))
	if !interrupted.Load() {
		t.Fatal("the installed Run did not reach a checkpoint that names its plugin")
	}
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("cancellation interrupted an already reserved checkpoint: %+v", finished.Outcome)
	}
}

package bootstrap

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	framehost "github.com/Tangerg/frame/runtime/host"
)

func TestPluginCheckpointSettlesWhenItsCallerCancels(t *testing.T) {
	cfg := testRuntimeConfig(t)
	var interrupted atomic.Bool
	commit := cfg.stores.CommitPluginReferences
	cfg.stores.CommitPluginReferences = func(ctx context.Context, host framehost.Host, id string, checkpoint runs.ExecutorCheckpoint, apply func(context.Context) error) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		return commit(ctx, host, id, checkpoint, func(tx context.Context) error {
			if len(checkpoint.Bindings) > 0 && interrupted.CompareAndSwap(false, true) {
				cancel()
			}
			return apply(tx)
		})
	}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "memory"))
	id := new(installedServerKey(installed.ID, "memory"))
	r.poMCPTools(id, memoryToolsReady)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Finish an admitted checkpoint"}}, fixtureCommandKey("checkpoint-session")).(*protocol.SessionInfo)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	openingChanges := observeBefore(t, t.Context(), r.api, session.ID)
	result := r.Endpoint().Invoke(ctx, delivery.RunsStart, protocol.StartRunRequest{
		Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Finish this Run."}},
	}, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("checkpoint-run")})
	if result.Failure != nil {
		t.Fatalf("Run opening failed: %+v", result.Failure)
	}
	started := result.Value.(*protocol.Started)
	openingChanges.rootID = result.Value.(*protocol.Started).RunID
	awaitBoundary(t, openingChanges, "original opening")
	if !interrupted.Load() {
		t.Fatal("the installed Run did not reach a reserved binding checkpoint")
	}
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, started.RunID), "").(*protocol.RunDetail).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("cancellation interrupted an already reserved checkpoint: %+v", finished.Outcome)
	}
	r.close()
	db, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var orphaned int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM plugin_binding_records record
		WHERE NOT EXISTS (SELECT 1 FROM executor_checkpoint_bindings WHERE binding_digest=record.digest)
		  AND NOT EXISTS (SELECT 1 FROM plugin_commands WHERE binding_digest=record.digest)`).Scan(&orphaned); err != nil {
		t.Fatal(err)
	}
	if orphaned != 0 {
		t.Fatalf("completed Run left %d bindings without an owner", orphaned)
	}
}

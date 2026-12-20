package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sqlite3 "modernc.org/sqlite"
	sqlite3lib "modernc.org/sqlite/lib"
)

// Activation binds the private database to the verified Runtime store; a manual
// trigger verifies it again before it captures work.
func TestManualScheduleDoesNotCaptureWorkWithoutItsRuntimeStore(t *testing.T) {
	cfg := testRuntimeConfig(t)
	var discovered atomic.Pointer[protocol.DiscoverResponse]
	var unavailable atomic.Bool
	var withheld atomic.Int64
	r := poMCPOpenWithHostFault(t, cfg, func(next hostEndpoint) hostEndpoint {
		return hostEndpointFunc(func(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
			if unavailable.Load() && invocation.Member() == "runtime.describe" {
				withheld.Add(1)
				return framevalue.JSON{}, errors.New("Runtime discovery is unavailable")
			}
			reply, err := next.InvokeFrame(ctx, invocation, emit)
			if err == nil && invocation.Member() == "runtime.describe" {
				var desc protocol.DiscoverResponse
				if err := json.Unmarshal(reply.Bytes(), &desc); err != nil {
					return framevalue.JSON{}, err
				}
				discovered.Store(&desc)
			}
			return reply, err
		})
	})
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	definition := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Title: "Manual schedule", Instructions: "Run once in the verified Runtime.",
		Cron: "0 * * * *", TimeZone: "UTC",
	}), "create-manual-schedule")
	request := scheduleRunRequest(r, definition.Id)

	unavailable.Store(true)
	command := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{
		IdempotencyKey: "trigger-without-runtime-discovery",
	})
	if withheld.Load() != 1 || command.Failure == nil {
		t.Fatalf("manual dispatch accepted without Runtime discovery: calls=%d result=%+v", withheld.Load(), command)
	}

	db, err := persistencefixture.OpenExistingSQL(filepath.Join(cfg.stores.DataDirectory, "plugins", "data", installed.ID, "schedules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var captured int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM manual_firings").Scan(&captured); err != nil {
		t.Fatal(err)
	}
	if captured != 0 {
		t.Fatalf("unverified Runtime left captured work: captures=%d", captured)
	}

	unavailable.Store(false)
	accepted := readScheduleRun(r, request, "trigger-with-verified-runtime")
	var scope, runID, sessionID string
	var store protocol.Store
	if err := db.QueryRowContext(t.Context(), `SELECT t.store_id,t.generation,json_extract(f.captured_request_json,'$.scope'), json_extract(c.reply,'$.value.runId'),json_extract(c.reply,'$.value.sessionId')
     FROM runtime_target t JOIN manual_firings f ON f.runtime_target_id=t.id JOIN commands c ON c.id=f.command_id`).Scan(&store.ID, &store.Generation, &scope, &runID, &sessionID); err != nil {
		t.Fatal(err)
	}
	desc := discovered.Load()
	if desc == nil || desc.Scope == r.Endpoint().Scope(t.Context()) || desc.Actor.Kind != protocol.ActorBackend || desc.Actor.Source == nil || desc.Actor.Source.InstallationID != installed.ID || desc.Store.ID != cfg.stores.Idempotency.StoreIdentity().ID || store != desc.Store || scope != desc.Scope || runID != accepted.RunId || sessionID != accepted.SessionId {
		t.Fatalf("capture disagrees with its accepted Run: store=%+v scope=%q run=%q receipt=%+v", store, scope, runID, accepted)
	}
	_, err = db.ExecContext(t.Context(), `DELETE FROM commands WHERE id = (SELECT command_id FROM manual_firings)`)
	if refusal, ok := errors.AsType[*sqlite3.Error](err); !ok || refusal.Code() != sqlite3lib.SQLITE_CONSTRAINT_FOREIGNKEY {
		t.Fatalf("a manual firing could lose its original command receipt: %v", err)
	}
}

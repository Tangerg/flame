package bootstrap

import (
	"context"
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
	var unavailable atomic.Bool
	var withheld atomic.Int64
	r := poMCPOpenWithHostFault(t, cfg, func(next hostEndpoint) hostEndpoint {
		return hostEndpointFunc(func(ctx context.Context, invocation frame.Invocation, emit frame.Send[framevalue.JSON]) (framevalue.JSON, error) {
			if unavailable.Load() && invocation.Member() == "runtime.discover" {
				withheld.Add(1)
				return framevalue.JSON{}, errors.New("Runtime discovery is unavailable")
			}
			return next.InvokeFrame(ctx, invocation, emit)
		})
	})
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := &protocol.MCPServerID{
		Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID},
		Name:   "schedules",
	}
	r.poMCPTools(server, scheduleToolsReady)
	definition := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Title: "Manual schedule", Instructions: "Run once in the verified Runtime.",
		Cron: "0 * * * *", TimeZone: "UTC",
	}), "create-manual-schedule")
	request := scheduleRunRequest(r, definition.Id)

	unavailable.Store(true)
	command := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{
		IdempotencyKey: "trigger-without-runtime-discovery",
		RequestMeta:    protocol.RequestMeta{ProtocolVersion: new(protocol.Version)},
	})
	if withheld.Load() != 1 || command.Failure == nil && command.Value.(*protocol.CallPluginResponse).Failure == nil {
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
	var namespace, runID string
	if err := db.QueryRowContext(t.Context(), "SELECT namespace, run_id FROM runtime_target CROSS JOIN manual_firings").Scan(&namespace, &runID); err != nil {
		t.Fatal(err)
	}
	if namespace != cfg.stores.Idempotency.Namespace().String() || runID != accepted.RunId {
		t.Fatalf("capture disagrees with its accepted Run: namespace=%q run=%q receipt=%+v", namespace, runID, accepted)
	}
	_, err = db.ExecContext(t.Context(), `DELETE FROM commands WHERE id = (
		SELECT json_extract(captured_request_json, '$.commandId') FROM manual_firings WHERE run_id = ?
	)`, runID)
	if refusal, ok := errors.AsType[*sqlite3.Error](err); !ok || refusal.Code() != sqlite3lib.SQLITE_CONSTRAINT_FOREIGNKEY {
		t.Fatalf("a manual firing could lose its original command receipt: %v", err)
	}
}

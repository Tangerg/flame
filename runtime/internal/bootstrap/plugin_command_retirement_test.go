package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestUnboundInstalledCommandRetiresBeforeLateDelivery(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	server := new(installedServerKey(installed.ID, "schedules"))
	r.poMCPTools(server, scheduleToolsReady)
	request := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Title: "Delayed command", Instructions: "Report the original command.", Cron: "0 0 1 1 *", TimeZone: "UTC",
	})
	options := protocol.CommandOptions{IdempotencyKey: "delayed-schedule-create"}
	lookup := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	r.must(delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, "retirement-for-"+lookup.Key)

	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, scheduleToolsReady)
	r.must(delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, "retirement-for-"+lookup.Key)
	if result := r.must(delivery.CommandsGet, lookup, "").(*protocol.CommandLookup); result.State != "retired" || result.Retirement == nil {
		t.Fatalf("unbound retirement was not retained: %+v", result)
	}
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrCommandRetired) {
		t.Fatalf("late command crossed its retirement: %+v", result)
	}
	if page := readSchedulePage(r); len(page.Rows) != 0 {
		t.Fatalf("retired command reached the Schedule: %+v", page)
	}
	created := readScheduleCreate(r, request, "deliberate-schedule-create")
	if page := readSchedulePage(r); len(page.Rows) != 1 || page.Rows[0].Id != created.Id {
		t.Fatalf("fresh command did not create exactly its Schedule: %+v", page)
	}
}

func TestPreparedInstalledCommandRetiresAfterRestartWithoutBackendDispatch(t *testing.T) {
	source := reviewExamplePackage(t)
	evidence := probeBackend(t, source, messageFault{method: reviewUpdateMethod, mode: "request"})
	cfg := testRuntimeConfig(t)
	var closeConnections func(context.Context) error
	host, err := assemble(t.Context(), cfg, newRuntimeLifetime(t.Context(), cfg.resources), func(ctx context.Context, deps toolEnvironmentDependencies) (toolEnvironment, error) {
		closeConnections = deps.framework.backends.Shutdown
		return buildToolEnvironment(ctx, deps)
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &poMCPRuntime{t: t, Instance: host}
	t.Cleanup(r.close)
	if err := host.application.recoverStartup(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.api, err = pluginProtocolHandler(host, cfg)
	if err != nil {
		t.Fatal(err)
	}
	startTestRuntime(t, host, r.api, cfg.stores)
	installed := poMCPActivate(r, source)
	server := new(installedServerKey(installed.ID, "reviews"))
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	db, err := persistencefixture.OpenRawSQL(cfg.stores.DataDirectory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER refuse_dispatch BEFORE UPDATE OF phase ON plugin_commands WHEN NEW.phase='dispatched' BEGIN SELECT RAISE(ABORT,'dispatch storage refused'); END`); err != nil {
		t.Fatal(err)
	}
	request := reviewRequest(t, installed, reviewUpdateMethod, resolveReview)
	options := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("prepared-review")}
	ctx, cancel := context.WithCancel(t.Context())
	result := r.Endpoint().Invoke(ctx, delivery.PluginsCall, request, options)
	cancel()
	if result.Failure == nil {
		t.Fatal("refused dispatch appeared successful")
	}
	if _, err := db.ExecContext(t.Context(), `DROP TRIGGER refuse_dispatch`); err != nil {
		t.Fatal(err)
	}
	id := operation.Identity(operation.Bind(t.Context(), cfg.stores.Idempotency.StoreIdentity().Scope(t.Context()), options.IdempotencyKey))
	command, found, err := cfg.stores.PluginCommands.Get(t.Context(), id)
	if err != nil || !found || command.Snapshot().Phase != plugin.CommandPrepared {
		t.Fatalf("prepared route=%v, %t, %v", command, found, err)
	}
	installed = stageCommandReplacement(t, r, installed, source)
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrPluginInUse)
	if err := closeConnections(t.Context()); err != nil {
		t.Fatal(err)
	}
	unavailable := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options)
	if !errors.Is(unavailable.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("prepared command did not report the unavailable connection: %+v", unavailable.Failure)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	assertUnresolvedInstallationIsHeld(t, r, installed, protocol.ErrPluginInUse)
	lookup := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	wrongStore := "idp_00000000000000000000000000000000"
	if result := r.Endpoint().Invoke(t.Context(), delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, protocol.CommandOptions{IdempotencyNamespace: wrongStore, IdempotencyKey: "retirement-for-" + lookup.Key}); !errors.Is(result.Failure, protocol.ErrScopeMismatch) {
		t.Fatalf("retirement crossed stores: %+v", result)
	}
	for range 2 {
		r.must(delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, "retirement-for-"+lookup.Key)
	}
	if result := r.must(delivery.CommandsGet, lookup, "").(*protocol.CommandLookup); result.State != "retired" || result.Retirement == nil {
		t.Fatalf("retirement not publicly observable: %+v", result)
	}
	r.must(delivery.PluginsSelect, selectStaged(r.installation(installed.ID)), "select-after-retirement")
	r = reopenPluginRuntime(t, r, &cfg)
	if result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, options); !errors.Is(result.Failure, protocol.ErrCommandRetired) {
		t.Fatalf("retired command was replayed: %+v", result)
	}
	if _, err := os.Stat(evidence); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retired command reached backend: %v", err)
	}
}

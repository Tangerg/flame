package bootstrap

import (
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

// Captured work and the Runs it started are names in one Runtime store.
// Another store must not receive them.
func TestSchedulesServeOnlyTheirRuntimeStore(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	saved := readScheduleCreate(r, scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "default"},
		Title:   "Original store", Instructions: "Run in the original store.", Cron: "0 * * * *", TimeZone: "UTC",
	}), fixtureCommandKey("create"))
	request := scheduleRunRequest(r, saved.Id)
	accepted := readScheduleRun(r, request, fixtureCommandKey("run-in-the-original-store"))
	waitForProtocolRunTerminal(t, t.Context(), r.api, accepted.RunId)
	r.close()
	questionCrashDatabase(t, cfg.stores.DataDirectory, `UPDATE runtime_identity SET store_id = lower(hex(randomblob(16)))`)
	reopenTestStores(t, &cfg)
	r = poMCPOpen(t, cfg)
	r.mustFail(delivery.PluginsCall, request, fixtureCommandKey("run-in-another-store"), protocol.ErrPluginUnavailable)
	sessions := r.must(delivery.SessionsList, protocol.ListSessionsRequest{}, "").(*protocol.Page[protocol.SessionCard])
	if len(sessions.Data) != 1 || sessions.Data[0].ID != accepted.SessionId {
		t.Fatalf("a schedule ran in another store: %+v", sessions.Data)
	}
}

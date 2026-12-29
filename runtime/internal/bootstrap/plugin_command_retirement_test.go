package bootstrap

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestUnboundInstalledCommandRetiresBeforeLateDelivery(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "schedules"))
	r.awaitTool(installed.ID, "schedules_list")
	request := scheduleCreateRequest(r, testsupport.SchedulesCreateV2Input{
		Locator: &testsupport.SchedulesCreateV2InputLocator{Kind: "default"},
		Title:   "Delayed command", Instructions: "Report the original command.", Cron: "0 0 1 1 *", TimeZone: "UTC",
	})
	options := protocol.CommandOptions{IdempotencyKey: "delayed-schedule-create"}
	lookup := protocol.GetCommandRequest{Key: options.IdempotencyKey}
	r.must(delivery.CommandsRetire, protocol.RetireCommandRequest{Key: lookup.Key}, "retirement-for-"+lookup.Key)

	r = reopenPluginRuntime(t, r, &cfg)
	r.awaitTool(installed.ID, "schedules_list")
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

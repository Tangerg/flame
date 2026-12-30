package bootstrap

import (
	"context"
	"time"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func readSchedulePage(r *poMCPRuntime) *testsupport.SchedulesListV2Output {
	r.t.Helper()
	request := r.selectedRequest("schedules", testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{})
	return pluginOutput[testsupport.SchedulesListV2Output](r, request, "")
}

// A provider can publish its tools while its worker is still recovering
// the original Run from a lost opening reply.
func awaitRecoveredScheduleRun(r *poMCPRuntime, installed *installedFixture, runID string) {
	t := r.t
	t.Helper()
	r.awaitTool(installed.ID, "schedules_list")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	topic := protocol.Topic{Name: protocol.TopicContribution, Source: new(installed.source("schedules-provider"))}
	page := awaitRuntimeState(t, ctx, r.api, topic, "recovered manual schedule", func(context.Context) (*testsupport.SchedulesListV2Output, error) {
		return readSchedulePage(r), nil
	}, func(page *testsupport.SchedulesListV2Output) bool {
		return len(page.Rows) == 1 && page.Rows[0].LatestRun != nil
	})
	if got := page.Rows[0].LatestRun.RunId; got != runID {
		t.Fatalf("schedule recovered Run %s, want the original %s", got, runID)
	}
}

func scheduleRunRequest(r *poMCPRuntime, id string) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesRunNowV2Method, testsupport.SchedulesRunNowV2Input{Id: id})
}

func readScheduleRun(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesRunNowV2Output {
	r.t.Helper()
	return pluginOutput[testsupport.SchedulesRunNowV2Output](r, request, key)
}

func scheduleCreateRequest(r *poMCPRuntime, draft testsupport.SchedulesCreateV2Input) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesCreateV2Method, draft)
}

func readScheduleCreate(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesCreateV2Output {
	r.t.Helper()
	return pluginOutput[testsupport.SchedulesCreateV2Output](r, request, key)
}

func scheduleUpdateRequest(r *poMCPRuntime, input testsupport.SchedulesUpdateV2Input) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesUpdateV2Method, input)
}

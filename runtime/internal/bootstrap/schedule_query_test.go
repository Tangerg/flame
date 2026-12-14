package bootstrap

import (
	"slices"

	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func scheduleToolsReady(tools []protocol.MCPTool) bool {
	return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "list" })
}

func readSchedulePage(r *poMCPRuntime) *testsupport.SchedulesListV2Output {
	r.t.Helper()
	request := r.selectedRequest("schedules", testsupport.SchedulesCapabilityJSON, testsupport.SchedulesListV2Method, testsupport.SchedulesListV2Input{})
	return pluginOutput[testsupport.SchedulesListV2Output](r, request, "")
}

func scheduleRunRequest(r *poMCPRuntime, id string) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesCapabilityJSON, testsupport.SchedulesRunNowV2Method, testsupport.SchedulesRunNowV2Input{Id: id})
}

func readScheduleRun(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesRunNowV2Output {
	r.t.Helper()
	return pluginOutput[testsupport.SchedulesRunNowV2Output](r, request, key)
}

func scheduleCreateRequest(r *poMCPRuntime, draft testsupport.SchedulesCreateV2Input) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesCapabilityJSON, testsupport.SchedulesCreateV2Method, draft)
}

func readScheduleCreate(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesCreateV2Output {
	r.t.Helper()
	return pluginOutput[testsupport.SchedulesCreateV2Output](r, request, key)
}

func scheduleUpdateRequest(r *poMCPRuntime, input testsupport.SchedulesUpdateV2Input) protocol.CallPluginRequest {
	r.t.Helper()
	return r.selectedRequest("schedules", testsupport.SchedulesCapabilityJSON, testsupport.SchedulesUpdateV2Method, input)
}

package bootstrap

import (
	json "encoding/json/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func scheduleToolsReady(tools []protocol.MCPTool) bool {
	return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "list_schedules" })
}

func scheduleQuery(r *poMCPRuntime, query protocol.PageQuery) protocol.CallPluginRequest {
	r.t.Helper()
	providers := r.must(delivery.PluginsListProviders, struct{}{}, "").(*protocol.List[protocol.PluginProviderSelection])
	installations := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.List[protocol.PluginInstallation])
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.SchedulesCapabilityJSON))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, provider := range providers.Data {
		if provider.Role != "schedules" {
			continue
		}
		for _, installation := range installations.Data {
			if installation.ID != provider.InstallationID {
				continue
			}
			input, err := json.Marshal(testsupport.SchedulesListInput{Cursor: query.Cursor, Limit: schedulePageLimit(r.t, query.Limit)})
			if err != nil {
				r.t.Fatal(err)
			}
			return protocol.CallPluginRequest{
				Route: protocol.PluginCallRoute{
					InstallationID: installation.ID,
					Digest:         installation.Selected.Digest,
					Contribution:   provider.Contribution,
					Contract:       string(contracts.Identity().Bytes()),
					Method:         testsupport.SchedulesListV2Method,
					Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID},
				},
				Input: string(input),
			}
		}
	}
	r.t.Fatal("selected schedule contribution unavailable")
	return protocol.CallPluginRequest{}
}

func readSchedulePage(r *poMCPRuntime, query protocol.PageQuery) *protocol.Page[*testsupport.SchedulesCatalogEntry] {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, scheduleQuery(r, query), "").(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatal(reply.Failure)
	}
	var page testsupport.SchedulesPage
	if err := json.Unmarshal([]byte(reply.Output), &page); err != nil {
		r.t.Fatal(err)
	}
	return protocol.NewPageWithCursor(page.Rows, page.NextCursor)
}

func scheduleRunRequest(r *poMCPRuntime, id string) protocol.CallPluginRequest {
	r.t.Helper()
	request := scheduleQuery(r, protocol.PageQuery{})
	input, err := json.Marshal(testsupport.SchedulesItemInput{Id: id})
	if err != nil {
		r.t.Fatal(err)
	}
	request.Route.Method, request.Input = testsupport.SchedulesRunNowV2Method, string(input)
	return request
}

func readScheduleRun(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesRunNowV2OutputSchedulingRunReference {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatal(reply.Failure)
	}
	var value testsupport.SchedulesRunNowV2OutputSchedulingRunReference
	if err := json.Unmarshal([]byte(reply.Output), &value, json.RejectUnknownMembers(true)); err != nil {
		r.t.Fatal(err)
	}
	return &value
}

func scheduleCreateRequest(r *poMCPRuntime, draft testsupport.SchedulesDraft) protocol.CallPluginRequest {
	r.t.Helper()
	request := scheduleQuery(r, protocol.PageQuery{})
	if draft.ModelSelection == nil {
		draft.ModelSelection = &testsupport.SchedulesCreateV2InputModelSelection{}
	}
	input, err := json.Marshal(draft)
	if err != nil {
		r.t.Fatal(err)
	}
	request.Route.Method, request.Input = testsupport.SchedulesCreateV2Method, string(input)
	return request
}

func readScheduleCreate(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *testsupport.SchedulesCreateV2OutputScheduleSnapshot {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatal(reply.Failure)
	}
	var snapshot testsupport.SchedulesCreateV2OutputScheduleSnapshot
	if err := json.Unmarshal([]byte(reply.Output), &snapshot); err != nil {
		r.t.Fatal(err)
	}
	return &snapshot
}

func scheduleUpdateRequest(r *poMCPRuntime, input testsupport.SchedulesUpdateInput) protocol.CallPluginRequest {
	r.t.Helper()
	request := scheduleQuery(r, protocol.PageQuery{})
	if input.ModelSelection == nil {
		input.ModelSelection = &testsupport.SchedulesModelPatch{}
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		r.t.Fatal(err)
	}
	request.Route.Method, request.Input = testsupport.SchedulesUpdateV2Method, string(encoded)
	return request
}

func schedulePageLimit(t testing.TB, limit *int) framevalue.Number {
	if limit == nil {
		return framevalue.Number{}
	}
	return generatedNumber(t, strconv.Itoa(*limit))
}

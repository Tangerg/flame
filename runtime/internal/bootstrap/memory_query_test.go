package bootstrap

import (
	json "encoding/json/v2"
	"slices"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	memorycontract "github.com/Tangerg/flame/packages/go-sdk/plugin/memory"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func memoryQuery(r *poMCPRuntime, input memorycontract.ListInput) (protocol.CallPluginRequest, error) {
	providers := r.must(delivery.PluginsListProviders, struct{}{}, "").(*protocol.Page[protocol.PluginProviderSelection])
	installations := r.must(delivery.PluginsList, struct{}{}, "").(*protocol.Page[protocol.PluginInstallation])
	contracts, err := plugincontract.ParseCapability([]byte(memorycontract.CapabilityJSON))
	if err != nil {
		return protocol.CallPluginRequest{}, err
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return protocol.CallPluginRequest{}, err
	}
	for _, provider := range providers.Data {
		if provider.Role != "memory" {
			continue
		}
		for _, installation := range installations.Data {
			if installation.ID != provider.InstallationID {
				continue
			}
			if !installation.Enabled {
				return protocol.CallPluginRequest{}, protocol.ErrPluginUnavailable
			}
			return protocol.CallPluginRequest{
				Route: protocol.PluginCallRoute{
					InstallationID: installation.ID,
					Digest:         installation.Selected.Digest,
					Contribution:   provider.Contribution,
					Contract:       string(contracts.Identity().Bytes()),
					Method:         memorycontract.ListV3Method,
					Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID},
				},
				Input: string(encoded),
			}, nil
		}
	}
	return protocol.CallPluginRequest{}, protocol.ErrPluginUnavailable
}

func memoryQueryResult(r *poMCPRuntime, input memorycontract.ListInput) protocol.OperationResult {
	request, err := memoryQuery(r, input)
	if err != nil {
		return protocol.OperationResult{Failure: protocol.ProjectError(err)}
	}
	return r.Endpoint().Invoke(r.t.Context(), delivery.PluginsCall, request, protocol.CallMetadata{RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
}

func readMemoryPage(r *poMCPRuntime, input memorycontract.ListInput) *protocol.Page[*memorycontract.ListV3OutputContractItem] {
	r.t.Helper()
	result := memoryQueryResult(r, input)
	if result.Failure != nil {
		r.t.Fatal(result.Failure)
	}
	reply := result.Value.(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatal(reply.Failure)
	}
	var page memorycontract.Page
	if err := json.Unmarshal([]byte(reply.Output), &page); err != nil {
		r.t.Fatal(err)
	}
	return protocol.NewPageWithCursor(page.Rows, page.NextCursor)
}

func memoryAddRequest(r *poMCPRuntime, input memorycontract.AddInput) protocol.CallPluginRequest {
	r.t.Helper()
	request, err := memoryQuery(r, memorycontract.ListInput{})
	if err != nil {
		r.t.Fatal(err)
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		r.t.Fatal(err)
	}
	request.Route.Method, request.Input = memorycontract.AddV3Method, string(encoded)
	return request
}

func mustMemoryAdd(r *poMCPRuntime, request protocol.CallPluginRequest, key string) *memorycontract.AddV3OutputContractItem {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatal(reply.Failure)
	}
	var result memorycontract.AddResult
	if err := json.Unmarshal([]byte(reply.Output), &result); err != nil {
		r.t.Fatal(err)
	}
	if result.Item == nil {
		r.t.Fatal("memory add returned no created item")
	}
	return result.Item
}

func memoryToolsReady(tools []protocol.MCPTool) bool {
	return slices.ContainsFunc(tools, func(value protocol.MCPTool) bool { return value.Name == memorycontract.SearchToolName })
}

func generatedJSON(t testing.TB, value any) framevalue.JSON {
	t.Helper()
	encoded, err := framevalue.EncodeJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func generatedNumber(t testing.TB, text string) framevalue.Number {
	t.Helper()
	number, err := framevalue.ParseNumber([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return number
}

func generatedInteger(t testing.TB, number framevalue.Number) uint64 {
	t.Helper()
	var integer uint64
	if err := framevalue.DecodeValue([]byte(number.String()), &integer, "generated integer"); err != nil {
		t.Fatal(err)
	}
	return integer
}

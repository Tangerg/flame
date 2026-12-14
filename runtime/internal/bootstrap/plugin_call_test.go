package bootstrap

import (
	json "encoding/json/v2"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func installedCapabilityRequests(t *testing.T, installation *protocol.PluginInstallation, contribution, descriptor string) func(string, any) protocol.CallPluginRequest {
	t.Helper()
	contract, err := plugincontract.ParseCapability([]byte(descriptor))
	if err != nil {
		t.Fatal(err)
	}
	return func(method string, input any) protocol.CallPluginRequest {
		t.Helper()
		return installationCall(installation, contribution, contract.Identity().String(), method, generatedJSON(t, input).String())
	}
}

func installationCall(installation *protocol.PluginInstallation, contribution, contract, method, input string) protocol.CallPluginRequest {
	return protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installation.ID, Digest: installation.Selected.Digest,
			Contribution: contribution, Contract: contract, Method: method,
			Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID},
		},
		Input: input,
	}
}

func (r *poMCPRuntime) selectedRequest(role, descriptor, method string, input any) protocol.CallPluginRequest {
	r.t.Helper()
	providers := r.must(delivery.PluginsListProviders, struct{}{}, "").(*protocol.List[protocol.PluginProviderSelection])
	for _, provider := range providers.Data {
		if provider.Role == role {
			installed := r.pluginInstallation(provider.InstallationID)
			request := installedCapabilityRequests(r.t, installed, provider.Contribution, descriptor)
			return request(method, input)
		}
	}
	r.t.Fatalf("no selected provider for %s", role)
	return protocol.CallPluginRequest{}
}

func (r *poMCPRuntime) mustPluginCall(request protocol.CallPluginRequest, key string) string {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
	if reply.Failure != nil {
		r.t.Fatalf("%s: %+v", request.Route.Method, reply.Failure)
	}
	return reply.Output
}

func pluginOutput[T any](r *poMCPRuntime, request protocol.CallPluginRequest, key string) *T {
	r.t.Helper()
	result := r.mustPluginCall(request, key)
	var value T
	if err := json.Unmarshal([]byte(result), &value, json.RejectUnknownMembers(true)); err != nil {
		r.t.Fatalf("%s: %v", request.Route.Method, err)
	}
	return &value
}

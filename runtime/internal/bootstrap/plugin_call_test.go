package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/protocol"

	framecall "github.com/Tangerg/frame/sdk/go/call"
)

func installedCapabilityRequests(t *testing.T, installation *installedFixture, contribution string) func(string, any) protocol.CallPluginRequest {
	t.Helper()
	return func(method string, input any) protocol.CallPluginRequest {
		t.Helper()
		return installationCall(installation, contribution, method, generatedJSON(t, input).String())
	}
}

func installationCall(installation *installedFixture, contribution, method, input string) protocol.CallPluginRequest {
	return protocol.CallPluginRequest{InvocationTarget: protocol.InvocationTarget{Source: installation.source(contribution), Operation: method, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.ID}}, Input: []byte(input)}
}

func (r *poMCPRuntime) selectedRequest(role, method string, input any) protocol.CallPluginRequest {
	r.t.Helper()
	choice := r.role(role)
	if choice.Selected != nil {
		source := *choice.Selected
		return protocol.CallPluginRequest{InvocationTarget: protocol.InvocationTarget{Source: source, Operation: method, Target: framecall.Target{Scope: extension.ScopeInstallation, Reference: source.InstallationID}}, Input: generatedJSON(r.t, input).Bytes()}
	}
	r.t.Fatalf("no selected provider for %s", role)
	return protocol.CallPluginRequest{}
}

func (r *poMCPRuntime) mustPluginCall(request protocol.CallPluginRequest, key string) string {
	r.t.Helper()
	reply := r.must(delivery.PluginsCall, request, key).(*protocol.PluginOutput)
	return string(reply.Output)
}

func pluginOutput[T any](r *poMCPRuntime, request protocol.CallPluginRequest, key string) *T {
	r.t.Helper()
	result := r.mustPluginCall(request, key)
	var value T
	if err := json.Unmarshal([]byte(result), &value, json.RejectUnknownMembers(true)); err != nil {
		r.t.Fatalf("%s: %v", request.Operation, err)
	}
	return &value
}

func (r *poMCPRuntime) pluginRefusal(request protocol.CallPluginRequest, key string) protocol.PluginFailure {
	r.t.Helper()
	result := r.invoke(delivery.PluginsCall, request, key)
	if !errors.Is(result.Failure, protocol.ErrPluginRefused) || result.Value != nil || (result.Receipt == nil) != (key == "") {
		r.t.Fatalf("%s: expected original refusal, got %+v", request.Operation, result)
	}
	refusal := result.Failure.Problem().Plugin
	if refusal == nil || refusal.Source != request.Source || refusal.Operation != request.Operation || refusal.Message == "" {
		r.t.Fatalf("%s: lost refusal provenance: %+v", request.Operation, refusal)
	}
	return *refusal
}

func (r *poMCPRuntime) role(name string) protocol.Role {
	r.t.Helper()
	rows := r.must(delivery.BindingsRoles, protocol.ListRolesRequest{Role: name}, "").(*protocol.Page[protocol.Role])
	if len(rows.Data) != 1 || rows.Data[0].Role != name || rows.Data[0].Version == "" {
		r.t.Fatalf("expected one versioned role %q, got %+v", name, rows)
	}
	return rows.Data[0]
}

func (r *poMCPRuntime) choose(role, installation, contribution string) protocol.ChooseRoleRequest {
	r.t.Helper()
	current := r.role(role)
	for _, candidate := range current.Candidates {
		if candidate.InstallationID == installation && candidate.ContributionID == contribution {
			return protocol.ChooseRoleRequest{Role: role, Version: current.Version, Selected: &candidate}
		}
	}
	r.t.Fatalf("missing candidate %s/%s for %s: %+v", installation, contribution, role, current)
	return protocol.ChooseRoleRequest{}
}

func (r *poMCPRuntime) composition(contract string) protocol.Composition {
	r.t.Helper()
	page := r.must(delivery.BindingsCompositions, protocol.ListCompositionsRequest{Contract: contract}, "").(*protocol.Page[protocol.Composition])
	if len(page.Data) != 1 || page.Data[0].Contract != contract || page.Data[0].Version == "" {
		r.t.Fatalf("expected one versioned composition %q, got %+v", contract, page)
	}
	return page.Data[0]
}

func (r *poMCPRuntime) compose(contract string, members ...protocol.Source) protocol.ComposeRequest {
	r.t.Helper()
	current := r.composition(contract)
	return protocol.ComposeRequest{Contract: contract, Version: current.Version, Members: members}
}

func (f *installedFixture) source(contribution string) protocol.Source {
	for _, declared := range f.Details.Contributions {
		if declared.ID == contribution {
			return declared.Source
		}
	}
	panic("undeclared test contribution " + contribution)
}

func (f *installedFixture) pointSource(id string) protocol.Source {
	for _, point := range f.Details.Values {
		if point.ID == id {
			return point.Source
		}
	}
	panic("undeclared point value " + id)
}

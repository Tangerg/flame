package bootstrap

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestPluginCompositionCommitsWithItsOriginalAcknowledgement(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "guardrails"))
	contract, err := pluginsdk.ModelInputContract()
	if err != nil {
		t.Fatal(err)
	}
	const (
		key              = "configure-original-composition"
		listCompositions = delivery.Name("bindings.compositions")
	)
	request := protocol.SetPluginCompositionRequest{
		Contract: contract.Identity().String(),
		Members:  []protocol.PluginCompositionMember{{InstallationID: installed.ID, Contribution: "guardrails-input"}},
	}
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.PluginsSetComposition, request, protocol.CallMetadata{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("set composition succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	page := r.must(listCompositions, struct{}{}, "").(*protocol.List[protocol.PluginComposition])
	if len(page.Data) != 0 {
		t.Fatalf("%d compositions escaped the acknowledgement transaction", len(page.Data))
	}
	first := r.must(delivery.PluginsSetComposition, request, key).(*protocol.PluginComposition)
	resolution := protocol.ResolveBindingsRequest{Kind: protocol.BindingComposition, Contract: &request.Contract}
	bindings := r.must(delivery.BindingsResolve, resolution, "").(*protocol.Resolved)
	source := protocol.Source{InstallationID: installed.ID, Release: installed.Selected.Digest, ContributionID: "guardrails-input", Contract: contract.Config().Reference, ContractDigest: contract.Identity().Digest().String()}
	if !bindings.Ready || bindings.Version == "" || !slices.Equal(bindings.Bindings, []protocol.Source{source}) {
		t.Fatal("composition did not resolve the exact installed release")
	}
	requirements := protocol.ResolveBindingsRequest{Kind: protocol.BindingRequirements, Owner: &source}
	if !r.must(delivery.BindingsResolve, requirements, "").(*protocol.Resolved).Ready {
		t.Fatal("original owner is not ready")
	}
	source.ContractDigest = installed.Selected.Digest
	r.mustFail(delivery.BindingsResolve, requirements, "", protocol.ErrSourceChanged)
	clear := protocol.SetPluginCompositionRequest{Contract: request.Contract, Members: []protocol.PluginCompositionMember{}}
	r.must(delivery.PluginsSetComposition, clear, "clear-after-original-composition")
	replayed := r.must(delivery.PluginsSetComposition, request, key).(*protocol.PluginComposition)
	if first.Contract != request.Contract || replayed.Contract != first.Contract ||
		!slices.Equal(first.Members, request.Members) || !slices.Equal(replayed.Members, first.Members) {
		t.Fatalf("original composition members = %+v, replayed = %+v", first.Members, replayed.Members)
	}
	page = r.must(listCompositions, struct{}{}, "").(*protocol.List[protocol.PluginComposition])
	if len(page.Data) != 1 || page.Data[0].Contract != request.Contract || len(page.Data[0].Members) != 0 {
		t.Fatal("replay changed the later cleared composition")
	}
	if current := r.must(delivery.BindingsResolve, resolution, "").(*protocol.Resolved); len(current.Bindings) != 0 || current.Version == bindings.Version {
		t.Fatal("replay restored the original executable composition")
	}
}

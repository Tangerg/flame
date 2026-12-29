package bootstrap

import (
	"path/filepath"
	"reflect"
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
	const key = "configure-original-composition"
	request := r.compose(contract.Config().Reference, installed.source("guardrails-input"))
	allowReceipt := refuseCommandReceipt(t, cfg.stores.DataDirectory)
	failed := r.Endpoint().Invoke(t.Context(), delivery.BindingsCompose, request, protocol.CommandOptions{
		IdempotencyKey: key})
	allowReceipt()
	if failed.Failure == nil {
		t.Fatal("set composition succeeded with a refused receipt")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	if current := r.composition(request.Contract); len(current.Members) != 0 || current.Version != request.Version || len(current.Candidates) != 1 {
		t.Fatalf("composition escaped the acknowledgement transaction: %+v", current)
	}
	first := r.must(delivery.BindingsCompose, request, key).(*protocol.Composition)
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
	clearing := r.compose(request.Contract)
	cleared := r.must(delivery.BindingsCompose, clearing, "clear-after-original-composition").(*protocol.Composition)
	if cleared.Version == first.Version {
		t.Fatal("clear did not change composition version")
	}
	r.mustFail(delivery.BindingsCompose, request, fixtureCommandKey("stale-composition"), protocol.ErrSourceChanged)
	replayed := r.must(delivery.BindingsCompose, request, key).(*protocol.Composition)
	if first.Contract != request.Contract || replayed.Contract != first.Contract || replayed.Version != first.Version ||
		len(first.Members) != 1 || first.Members[0].Resolved == nil || *first.Members[0].Resolved != request.Members[0] ||
		first.Members[0].Choice.ContractDigest != request.Members[0].ContractDigest || !reflect.DeepEqual(replayed.Members, first.Members) {
		t.Fatalf("original composition members = %+v, replayed = %+v", first.Members, replayed.Members)
	}
	if current := r.composition(request.Contract); len(current.Members) != 0 || current.Version != cleared.Version {
		t.Fatal("replay changed the later cleared composition")
	}
	if current := r.must(delivery.BindingsResolve, resolution, "").(*protocol.Resolved); len(current.Bindings) != 0 || current.Version == bindings.Version {
		t.Fatal("replay restored the original executable composition")
	}
}

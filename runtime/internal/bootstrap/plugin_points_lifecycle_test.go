package bootstrap

import (
	json "encoding/json/v2"
	"errors"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestInstalledReviewsPointUsesCapturedCollaboratorsAndCurrentConsumerLifetime(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	activate := func(source, key string) *installedFixture {
		t.Helper()
		installed := r.installAndInspect(source, fixtureCommandKey("install-"+key))
		r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, true), fixtureCommandKey("enable-"+key))
		return r.pluginInstallation(installed.ID)
	}
	wait := func(installed *installedFixture, name string) string {
		t.Helper()
		id := installedServerKey(installed.ID, name)
		r.waitServerState(t.Context(), id, protocol.MCPServerReady)
		return id
	}
	analyzerSource := reviewAuthorPackage(t, "review-analyzer")
	analyzer := activate(analyzerSource, "analyzer")
	wait(analyzer, "analyzer")
	consumerSource := reviewExamplePackage(t)
	consumer := activate(consumerSource, "consumer")
	consumerServer := wait(consumer, "reviews")
	request := reviewRequest(t, consumer, "io.github.tangerg.flame.examples/reviews.analyzers", `{}`)
	type analysis struct {
		Review   reviewSnapshot `json:"review"`
		Findings []struct {
			Code     string `json:"code"`
			Message  string `json:"message"`
			ReviewID string `json:"reviewId"`
			Revision int64  `json:"revision"`
		} `json:"findings"`
	}
	read := func(want int) analysis {
		t.Helper()
		reply := r.must(delivery.PluginsCall, request, "").(*protocol.PluginOutput)
		var value analysis
		if err := json.Unmarshal(reply.Output, &value, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if value.Review.ID != "example-review" || value.Review.Revision != 1 || value.Review.Status != "open" || len(value.Findings) != want {
			t.Fatalf("installed analysis lost its inspected owner: %+v", value)
		}
		for _, finding := range value.Findings {
			if finding.Code != "unresolvedReview" || finding.ReviewID != value.Review.ID || finding.Revision != value.Review.Revision {
				t.Fatalf("finding differs from inspected evidence: %+v", finding)
			}
		}
		return value
	}
	read(1)
	r.must(delivery.PluginsSetEnablement, r.enablement(analyzer.ID, false), fixtureCommandKey("disable-analyzer"))
	withdrawnPoint := protocol.ResolvePluginPointRequest{Owner: selectedRelease(consumer.PluginInstallation), PointID: consumer.Details.Points[0].ID, Target: request.Target, Attributes: []byte(`{"reviewStatus":"open"}`)}
	withdrawn := r.must(delivery.BindingsPoint, withdrawnPoint, "").(*protocol.PointResult)
	if len(withdrawn.Matches) != 0 {
		t.Fatalf("disabled analyzer remains publicly selectable: %+v", withdrawn.Matches)
	}
	r.waitServerState(t.Context(), consumerServer, protocol.MCPServerFailed)
	query := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{})
	if !errors.Is(query.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("new query ignored its unavailable captured collaborator: failure=%v value=%+v", query.Failure, query.Value)
	}
	mutation := reviewRequest(t, consumer, reviewUpdateMethod, resolveReview)
	const commandKey = "withdrawn-provider-update"
	refused := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, mutation, protocol.CommandOptions{IdempotencyKey: commandKey})
	if !errors.Is(refused.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("delivery turned a pre-admission refusal into uncertainty: %v", refused.Failure)
	}
	calling := operation.Bind(t.Context(), r.Endpoint().Scope(t.Context()), commandKey)
	if _, found, err := cfg.stores.PluginCommands.Get(t.Context(), operation.Identity(calling)); err != nil || found {
		t.Fatalf("unavailable activation admitted a command route: found=%t, %v", found, err)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(analyzer.ID, true), fixtureCommandKey("reenable-analyzer"))
	wait(analyzer, "analyzer")
	retired := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{})
	if !errors.Is(retired.Failure, protocol.ErrPluginUnavailable) {
		t.Fatalf("old catalog observation was retargeted to a new instance: %v", retired.Failure)
	}
	r.must(delivery.MCPServersReconnect, r.serverTarget(consumerServer), "refresh-original-consumer")
	r.poMCPTools(&consumerServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	read(1)
	second := activate(analyzerSource, "second-analyzer")
	wait(second, "analyzer")
	result := r.Endpoint().Invoke(t.Context(), delivery.PluginsCall, request, protocol.CommandOptions{})
	if result.Failure == nil {
		t.Fatal("current point values bypassed the consumer's frozen collaborators")
	}
	r.must(delivery.MCPServersReconnect, r.serverTarget(consumerServer), fixtureCommandKey("refresh-consumer"))
	r.poMCPTools(&consumerServer, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	read(2)
	other := activate(consumerSource, "other-consumer")
	wait(other, "reviews")
	r.must(delivery.PluginsSetEnablement, r.enablement(consumer.ID, false), fixtureCommandKey("disable-consumer"))
	point := protocol.ResolvePluginPointRequest{Owner: selectedRelease(consumer.PluginInstallation), PointID: consumer.Details.Points[0].ID, Target: request.Target, Attributes: []byte(`{"reviewStatus":"open"}`)}
	result = r.Endpoint().Invoke(t.Context(), delivery.BindingsPoint, point, protocol.CommandOptions{})
	if !errors.Is(result.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("disabled consumer borrowed another installation's declaration: %v", result.Failure)
	}
	point.Owner = selectedRelease(other.PluginInstallation)
	point.Target.Reference = other.ID
	values := r.must(delivery.BindingsPoint, point, "").(*protocol.PointResult)
	if len(values.Matches) != 2 {
		t.Fatalf("current consumer lost independent point contributors: %+v", values.Matches)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.must(delivery.PluginsSetEnablement, r.enablement(consumer.ID, true), "enable-restored-consumer")
	wait(consumer, "reviews")
	read(2)
}

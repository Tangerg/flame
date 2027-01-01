package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestGuardrailsInstalledInputRefusesDispatchWithoutRewritingAuthoredHistory(t *testing.T) {
	protected := "protected-guardrails-fixture-value"
	const public = "Public fixture input."
	var protectedCalls, publicCalls, processedCalls atomic.Int32
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		for _, message := range request.Messages {
			if strings.Contains(message.Text(), protected) {
				protectedCalls.Add(1)
			}
			if strings.Contains(message.Text(), public) {
				publicCalls.Add(1)
			}
			if strings.Contains(message.Text(), "[processed by contributor]") {
				processedCalls.Add(1)
			}
		}
		return completedTextResponse("public response"), nil
	})
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = scriptedProviders{model: model}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "guardrails"))
	r.requireIdleBackend(installed.ID)
	makeRequest := installedCapabilityRequests(t, installed, "guardrails-policy")
	request := makeRequest(testsupport.GuardrailsReplacePolicyV1Method, testsupport.GuardrailsReplacePolicyV1Input{
		ExpectedRevision: generatedNumber(t, "1"), Phrases: []string{protected},
	})
	if output := r.mustPluginCall(request, fixtureCommandKey("protect-phrase")); strings.Contains(output, protected) {
		t.Fatal("policy response disclosed the protected phrase")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	r.requireIdleBackend(installed.ID)
	contract, err := pluginsdk.ModelInputContract()
	if err != nil {
		t.Fatal(err)
	}
	methods := func() []string {
		return r.must(delivery.RuntimeDescribe, struct{}{}, "").(*protocol.DiscoverResponse).Methods
	}
	before := methods()
	contributor := installCallContributor(t, r, fixturePath("call-contributor"), "model-input", public, contract)
	source := contributor.source("contributor")
	r.must(delivery.BindingsCompose, r.compose(contract.Config().Reference, installed.source("guardrails-input"), source), fixtureCommandKey("guard-input"))
	if !slices.Equal(before, methods()) {
		t.Fatal("installing a model input contributor changed platform discovery")
	}
	doc := r.must(delivery.PluginsContract, protocol.GetPluginContractRequest{Source: source}, "").(*protocol.ContractDoc)
	if len(doc.Signatures) != 1 || doc.Signatures[0].Operation.Audience != "host" || doc.Signatures[0].Operation.Callable {
		t.Fatalf("model input admission = %+v", doc.Signatures)
	}
	direct := installationCall(contributor, "contributor", doc.Signatures[0].Operation.Name, "{}")
	direct.Target.Scope = extension.ScopeCall
	r.mustFail(delivery.PluginsCall, direct, "", protocol.ErrAudienceForbidden)
	for index, text := range []string{public, protected} {
		key := strconv.Itoa(index)
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Guarded work"}}, fixtureCommandKey("session-"+key)).(*protocol.SessionInfo)
		runID := r.runText(session.ID, text, fixtureCommandKey("start-"+key))
		run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		want := runoutcome.Completed
		if text == protected {
			want = runoutcome.Failed
		}
		if run.Outcome == nil || run.Outcome.Kind != want {
			t.Fatalf("guarded outcome: %+v", run)
		}
		items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: session.Key(), Order: protocol.ItemOrderAsc}, "").(*protocol.ItemPage)
		authored := false
		for _, item := range items.Data {
			if item.Kind == protocol.ItemUser && len(item.Body.Blocks) == 1 && item.Body.Blocks[0].Text == text {
				authored = true
			}
		}
		if !authored {
			t.Fatal("guardrails rewrote the separately owned user history")
		}
		encoded, err := json.Marshal(run)
		if err != nil || strings.Contains(string(encoded), protected) {
			t.Fatal("Run failure disclosed protected input")
		}
	}
	if protectedCalls.Load() != 0 || publicCalls.Load() != 0 || processedCalls.Load() == 0 {
		t.Fatalf("provider admission: protected=%d original=%d transformed=%d", protectedCalls.Load(), publicCalls.Load(), processedCalls.Load())
	}
	clearPolicy := makeRequest(testsupport.GuardrailsReplacePolicyV1Method, testsupport.GuardrailsReplacePolicyV1Input{
		ExpectedRevision: generatedNumber(t, "2"), Phrases: []string{},
	})
	r.mustPluginCall(clearPolicy, fixtureCommandKey("clear-policy"))
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Cleared policy"}}, fixtureCommandKey("session-cleared")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, protected, fixtureCommandKey("start-cleared"))
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || protectedCalls.Load() == 0 {
		t.Fatalf("cleared policy did not admit the original input: %+v, calls=%d", run.Outcome, protectedCalls.Load())
	}
	r.awaitBackend(installed.ID, protocol.BackendRunning)
}

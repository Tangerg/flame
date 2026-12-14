package bootstrap

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/flame/sdk/go/plugin/modelprovider"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
)

func TestModelRouterInstalledPolicyBindsNewRunWithoutRewritingSessionOrAcceptedRetry(t *testing.T) {
	var physicalCalls sync.Map
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = routerTestResolver{modelProviderAdapters: cfg.modelProviders, calls: &physicalCalls}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "modelrouter"))
	requireDisconnectedBackend(t, r, installed.ID)
	makeRequest := installedCapabilityRequests(t, installed, "modelrouter-policy", testsupport.ModelrouterCapabilityJSON)
	selected, err := model.New("openai", "gpt-5-mini")
	if err != nil {
		t.Fatal(err)
	}
	replace := func(revision, key string, rules ...*testsupport.ModelrouterReplacePolicyV1InputRule) {
		t.Helper()
		request := makeRequest(testsupport.ModelrouterReplacePolicyV1Method, testsupport.ModelrouterReplacePolicyV1Input{
			ExpectedRevision: generatedNumber(t, revision), Rules: rules,
		})
		pluginOutput[testsupport.ModelrouterReplacePolicyV1Output](r, request, key)
	}
	replace("1", "route-interaction", &testsupport.ModelrouterReplacePolicyV1InputRule{
		Use:       testsupport.ModelrouterReplacePolicyV1InputRuleUseInteraction,
		Selection: &testsupport.ModelrouterReplacePolicyV1InputSelection{Provider: selected.Provider(), Model: selected.Model()},
	})
	r = reopenPluginRuntime(t, r, &cfg)
	requireDisconnectedBackend(t, r, installed.ID)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Routed work"}, "router-session").(*protocol.Session)
	input := protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.InputBlock{{Type: protocol.ContentBlockText, Text: "Run with the selected model."}}}
	start := func() protocol.OperationResult {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, input, protocol.CallMetadata{IdempotencyKey: "routed-run", RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		return result
	}
	opening := start()
	if opening.Events == nil {
		t.Fatal("new routed Run did not open an observation")
	}
	for _, err := range opening.Events {
		if err != nil {
			t.Fatal(err)
		}
	}
	started := opening.Value.(*protocol.StartRunResponse)
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
	replace("2", "clear-routing")
	retried := start()
	if retried.Events != nil || *retried.Value.(*protocol.StartRunResponse) != *started {
		t.Fatalf("routed Run redelivery returned %+v, want the original receipt %+v without an observation", retried.Value, started)
	}
	run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.RunID}, "").(*protocol.RunRef)
	preference := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: session.ID}, "").(*protocol.Session)
	_, called := physicalCalls.Load(selected)
	if run.Outcome == nil || run.Outcome.Type != runoutcome.Completed || run.Provider != selected.Provider() || run.Model != selected.Model() || !called {
		t.Fatalf("selected identity did not reach the provider and accepted Run: %+v called=%t", run, called)
	}
	if preference.Provider != session.Provider || preference.Model != session.Model {
		t.Fatal("routing changed the separately owned Session preference")
	}
}

type routerTestResolver struct {
	modelProviderAdapters
	calls *sync.Map
}

func (r routerTestResolver) OpenChat(_ context.Context, selection model.Selection, _ modelprovider.Connection) (modeladapter.ResolvedChat, error) {
	provider := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		r.calls.Store(selection, true)
		return completedTextResponse("routed"), nil
	})}
	return testsupport.OfflineChat(provider, nil, nil, testsupport.Unpriced())
}

func (r routerTestResolver) RestoreChat(ctx context.Context, selection model.Selection, _ *modeladapter.ProviderCapture) (modeladapter.ResolvedChat, error) {
	return r.OpenChat(ctx, selection, modelprovider.Connection{})
}

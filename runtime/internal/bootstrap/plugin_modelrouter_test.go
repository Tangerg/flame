package bootstrap

import (
	"context"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/provider"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/model"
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
	makeRequest := installedCapabilityRequests(t, installed, "modelrouter-policy")
	selected, err := model.New("openai", "gpt-5-mini")
	if err != nil {
		t.Fatal(err)
	}
	replace := func(revision, key string, rules ...*testsupport.ModelrouterReplacePolicyV2InputRule) {
		t.Helper()
		request := makeRequest(testsupport.ModelrouterReplacePolicyV2Method, testsupport.ModelrouterReplacePolicyV2Input{
			ExpectedRevision: generatedNumber(t, revision), Rules: rules,
		})
		pluginOutput[testsupport.ModelrouterReplacePolicyV2Output](r, request, key)
	}
	replace("1", fixtureCommandKey("route-interaction"), &testsupport.ModelrouterReplacePolicyV2InputRule{
		Use:       testsupport.ModelrouterReplacePolicyV2InputRuleUseInteraction,
		Selection: &testsupport.ModelrouterReplacePolicyV2InputSelection{Provider: selected.Provider(), Model: selected.Model()},
	})
	r = reopenPluginRuntime(t, r, &cfg)
	requireDisconnectedBackend(t, r, installed.ID)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Routed work"}}, fixtureCommandKey("router-session")).(*protocol.SessionInfo)
	input := protocol.StartRunRequest{Target: existingTarget(session), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Run with the selected model."}}}
	start := func() protocol.OperationResult {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, input, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("routed-run")})
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		return result
	}
	watch := observeBefore(t, t.Context(), r.api, session.ID)
	opening := start()
	if opening.Events != nil {
		t.Fatal("runs.start unexpectedly opened a stream")
	}
	started := opening.Value.(*protocol.Started)
	watch.rootID = started.RunID
	awaitBoundary(t, watch, "routed run")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerReady)
	replace("2", fixtureCommandKey("clear-routing"))
	retried := start()
	if retried.Events != nil || *retried.Value.(*protocol.Started) != *started {
		t.Fatalf("routed Run redelivery returned %+v, want the original receipt %+v without an observation", retried.Value, started)
	}
	run := r.must(delivery.RunsGet, getRunRequest(t, r.api, started.RunID), "").(*protocol.RunDetail).Run
	preference := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: session.ID}, "").(*protocol.SessionInfo)
	_, called := physicalCalls.Load(selected)
	if run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed || run.Model.Provider != selected.Provider() || run.Model.Model != selected.Model() || !called {
		t.Fatalf("selected identity did not reach the provider and accepted Run: %+v called=%t", run, called)
	}
	if !reflect.DeepEqual(preference.Defaults, session.Defaults) {
		t.Fatal("routing changed the separately owned Session preference")
	}
}

type routerTestResolver struct {
	modelProviderAdapters
	calls *sync.Map
}

func (r routerTestResolver) OpenChat(_ context.Context, selection model.Selection, _ provider.Provider) (modeladapter.ResolvedChat, error) {
	provider := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
		r.calls.Store(selection, true)
		return completedTextResponse("routed"), nil
	})}
	return testsupport.OfflineChat(provider, nil, nil, testsupport.Unpriced())
}

func (r routerTestResolver) RestoreChat(ctx context.Context, selection model.Selection, _ *modeladapter.ProviderCapture) (modeladapter.ResolvedChat, error) {
	return r.OpenChat(ctx, selection, provider.Provider{})
}

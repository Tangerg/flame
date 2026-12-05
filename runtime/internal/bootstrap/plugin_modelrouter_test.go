package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	"github.com/Tangerg/flame/packages/go-sdk/model"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/modelprovider"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	modeladapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/model"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
)

func TestModelRouterInstalledPolicyBindsNewRunWithoutRewritingSessionOrAcceptedRetry(t *testing.T) {
	var physicalCalls sync.Map
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = routerTestResolver{modelProviderAdapters: cfg.modelProviders, calls: &physicalCalls}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "modelrouter"))
	requireDisconnectedBackend(t, r, installed.ID)
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.ModelrouterCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	selected, _ := model.New("openai", "gpt-5-mini")
	replace := func(revision uint64, rules string, key string) {
		t.Helper()
		requestInput := testsupport.ModelrouterReplaceInput{ExpectedRevision: generatedNumber(t, strconv.FormatUint(revision, 10))}
		if err := json.Unmarshal([]byte(rules), &requestInput.Rules); err != nil {
			t.Fatal(err)
		}
		input, err := framevalue.EncodeJSON(requestInput)
		if err != nil {
			t.Fatal(err)
		}
		request := protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "modelrouter-policy",
				Contract:       contracts.Identity().String(),
				Method:         testsupport.ModelrouterReplacePolicyV1Method,
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: input.String(),
		}
		result := r.must(delivery.PluginsCall, request, key).(*protocol.CallPluginResponse)
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
	}
	replace(1, `[{"use":"interaction","selection":{"provider":"openai","model":"gpt-5-mini","reasoningEffort":""}}]`, "route-interaction")
	r = reopenPluginRuntime(t, r, &cfg)
	requireDisconnectedBackend(t, r, installed.ID)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Routed work"}, "router-session").(*protocol.Session)
	input := protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Run with the selected model."}}}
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
	replace(2, `[]`, "clear-routing")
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

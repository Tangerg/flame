package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestGuardrailsInstalledInputRefusesDispatchWithoutRewritingAuthoredHistory(t *testing.T) {
	protected := "protected-guardrails-fixture-value"
	var protectedCalls, publicCalls atomic.Int32
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		for _, message := range request.Messages {
			if strings.Contains(message.Text(), protected) {
				protectedCalls.Add(1)
			}
			if strings.Contains(message.Text(), "Public fixture input.") {
				publicCalls.Add(1)
			}
		}
		return completedTextResponse("public response"), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "guardrails"))
	requireDisconnectedBackend(t, r, installed.ID)
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.GuardrailsCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}
	input, err := framevalue.EncodeJSON(testsupport.GuardrailsReplaceInput{ExpectedRevision: generatedNumber(t, "1"), Phrases: []string{protected}})
	if err != nil {
		t.Fatal(err)
	}
	result := r.must(delivery.PluginsCall, protocol.CallPluginRequest{
		Route: protocol.PluginCallRoute{
			InstallationID: installed.ID,
			Digest:         installed.Selected.Digest,
			Contribution:   "guardrails-policy",
			Contract:       contracts.Identity().String(),
			Method:         testsupport.GuardrailsReplacePolicyV1Method,
			Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
		},
		Input: input.String(),
	}, "protect-phrase").(*protocol.CallPluginResponse)
	if result.Failure != nil || strings.Contains(result.Output, protected) {
		t.Fatalf("policy result leaked or refused: %+v", result)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	requireDisconnectedBackend(t, r, installed.ID)
	contract, err := pluginsdk.ModelInputContract()
	if err != nil {
		t.Fatal(err)
	}
	r.must(delivery.PluginsSetComposition, protocol.SetPluginCompositionRequest{Contract: contract.Identity().String(), Members: []protocol.PluginCompositionMember{{InstallationID: installed.ID, Contribution: "guardrails-input"}}}, "guard-input")
	for index, text := range []string{"Public fixture input.", protected} {
		key := strconv.Itoa(index)
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Guarded work"}, "session-"+key).(*protocol.Session)
		started := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: text}}}, protocol.CallMetadata{IdempotencyKey: "start-" + key, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if started.Failure != nil {
			t.Fatal(started.Failure)
		}
		for _, err := range started.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
		runID := started.Value.(*protocol.StartRunResponse).RunID
		run := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
		want := runoutcome.Completed
		if text == protected {
			want = runoutcome.Failed
		}
		if run.Outcome == nil || run.Outcome.Type != want {
			t.Fatalf("guarded outcome: %+v", run)
		}
		items := r.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeSession, SessionID: session.ID}}, "").(*protocol.ListItemsResponse)
		authored := false
		for _, item := range items.Data {
			if item.Type == protocol.ItemTypeUserMessage && len(item.Content) == 1 && item.Content[0].Text == text {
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
	if protectedCalls.Load() != 0 || publicCalls.Load() == 0 {
		t.Fatalf("provider admission: protected=%d public=%d", protectedCalls.Load(), publicCalls.Load())
	}
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerConnected)
}

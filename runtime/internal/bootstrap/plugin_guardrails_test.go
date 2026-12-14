package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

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
	makeRequest := installedCapabilityRequests(t, installed, "guardrails-policy", testsupport.GuardrailsCapabilityJSON)
	request := makeRequest(testsupport.GuardrailsReplacePolicyV1Method, testsupport.GuardrailsReplacePolicyV1Input{
		ExpectedRevision: generatedNumber(t, "1"), Phrases: []string{protected},
	})
	if output := r.mustPluginCall(request, "protect-phrase"); strings.Contains(output, protected) {
		t.Fatal("policy response disclosed the protected phrase")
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
		runID := r.runText(session.ID, text, "start-"+key)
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
			if item.Type == protocol.ItemTypeUserMessage && len(item.Input) == 1 && item.Input[0].Text == text {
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

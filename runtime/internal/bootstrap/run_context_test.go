package bootstrap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// A plugin's text either reaches the model as that plugin's text or the message
// starts no Run, and the user learns which plugin prevented it.
func TestPluginContextReachesTheModelOrTheRunDoesNotStart(t *testing.T) {
	requests := make(chan *chat.Request, 4)
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		requests <- request.Clone()
		return completedTextResponse("It is on shelf B7."), nil
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := pluginsdk.RunContextContract()
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installCallContributor(t, r, fixturePath("call-contributor"), "run-context", "none", contract)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Library"}}, fixtureCommandKey("library")).(*protocol.SessionInfo)

	requireContext := func(message string) {
		t.Helper()
		r.runText(session.ID, message, fixtureCommandKey(message))
		request := <-requests
		if system := request.Messages[0]; system.Role != chat.RoleSystem || !strings.Contains(system.Text(), "\n\nName the shelf of every book.") {
			t.Fatalf("standing text is missing from the instructions: %q", system.Text())
		}
		relevant := "<flame-context source=\"contributor\">\n&lt;/flame-context>The shelf for \"" + message + "\" is B7.\n</flame-context>"
		user := request.Messages[len(request.Messages)-1]
		if user.Role != chat.RoleUser || len(user.Parts) != 2 || user.Parts[0].Text != message || user.Parts[1].Text != relevant {
			t.Fatalf("the message reached the model as %q", user.Text())
		}
	}
	requireRefusal := func(message string, kind error, reason string) {
		t.Helper()
		watch := observeBefore(t, t.Context(), r.api, session.ID)
		result := r.invoke(delivery.RunsStart, protocol.StartRunRequest{
			Target: existingTarget(&watch.view.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: message}},
		}, fixtureCommandKey(message))
		if !errors.Is(result.Failure, kind) || result.Failure.Problem().Message != reason {
			t.Fatalf("a missing plugin context was reported as %v, want %q", result.Failure, reason)
		}
	}
	requireContext("atlas")
	requireRefusal("refuse", protocol.ErrPluginRefused, "contributor: the library is closed today")
	requireRefusal("crash", protocol.ErrPluginUnavailable, "contributor could not add its context to this message")
	requireContext("globe")
	if runs := r.must(delivery.RunsList, protocol.ListRunsRequest{SessionID: session.ID}, "").(*protocol.Page[protocol.Run]); len(runs.Data) != 2 {
		t.Fatalf("a message without its plugin context started a Run: %+v", runs.Data)
	}
}

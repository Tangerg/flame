package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

// A plugin works with the collaborators that are enabled now. Nobody has to
// reconnect it when one is switched on or off, or when another one is added.
func TestInstalledReviewsFollowTheirEnabledAnalyzers(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	analyzerSource, consumerSource := reviewAuthorPackage(t, "review-analyzer"), reviewExamplePackage(t)
	analyzer := r.activate(analyzerSource, "analyzer")
	consumer := r.activate(consumerSource, "consumer")
	request := reviewRequest(t, consumer, "io.github.tangerg.flame.examples/reviews.analyzers", `{}`)
	read := func(want int) {
		t.Helper()
		reply := r.must(delivery.PluginsCall, request, "").(*protocol.PluginOutput)
		var value struct {
			Review   reviewSnapshot `json:"review"`
			Findings []struct {
				Code     string `json:"code"`
				Message  string `json:"message"`
				ReviewID string `json:"reviewId"`
				Revision int64  `json:"revision"`
			} `json:"findings"`
		}
		if err := json.Unmarshal(reply.Output, &value, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if value.Review.ID != "example-review" || value.Review.Revision != 1 || value.Review.Status != "open" || len(value.Findings) != want {
			t.Fatalf("want %d findings about the original review, got %+v", want, value)
		}
		for _, finding := range value.Findings {
			if finding.Code != "unresolvedReview" || finding.ReviewID != value.Review.ID || finding.Revision != value.Review.Revision {
				t.Fatalf("finding differs from inspected evidence: %+v", finding)
			}
		}
	}
	point := func(owner *installedFixture) protocol.OperationResult {
		t.Helper()
		target := request.Target
		target.Reference = owner.ID
		return r.invoke(delivery.BindingsPoint, protocol.ResolvePluginPointRequest{
			Owner: selectedRelease(owner.PluginInstallation), PointID: owner.Details.Points[0].ID,
			Target: target, Attributes: []byte(`{"reviewStatus":"open"}`),
		}, "")
	}
	requireMatches := func(owner *installedFixture, want int) {
		t.Helper()
		result := point(owner)
		if result.Failure != nil || len(result.Value.(*protocol.PointResult).Matches) != want {
			t.Fatalf("want %d matches, got %+v, %v", want, result.Value, result.Failure)
		}
	}

	read(1)
	requireMatches(consumer, 1)
	r.switchPlugin(analyzer, false, "disable-analyzer")
	requireMatches(consumer, 0)
	read(0)
	r.switchPlugin(analyzer, true, "reenable-analyzer")
	read(1)
	r.activate(analyzerSource, "second-analyzer")
	read(2)

	other := r.activate(consumerSource, "other-consumer")
	r.switchPlugin(consumer, false, "disable-consumer")
	if result := point(consumer); !errors.Is(result.Failure, protocol.ErrSourceChanged) {
		t.Fatalf("disabled consumer borrowed another installation's declaration: %v", result.Failure)
	}
	requireMatches(other, 2)
	commandKey := fixtureCommandKey("update-through-disabled-consumer")
	r.mustFail(delivery.PluginsCall, reviewRequest(t, consumer, reviewUpdateMethod, resolveReview), commandKey, protocol.ErrPluginUnavailable)
	calling := operation.Bind(t.Context(), r.Endpoint().Scope(t.Context()), commandKey)
	if _, found, err := cfg.stores.PluginCommands.Get(t.Context(), operation.Identity(calling)); err != nil || found {
		t.Fatalf("a disabled plugin was sent a command: found=%t, %v", found, err)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	r.switchPlugin(consumer, true, "enable-restored-consumer")
	read(2)
}

// The knowledge base reads the results that Deliverables publishes, and adds its
// passages to every message. Switching either of them neither stops a
// conversation nor loses one that waits for an answer.
func TestConversationsContinueWhileThePluginsBehindThemChange(t *testing.T) {
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		var asks, answered bool
		for _, message := range request.Messages {
			asks = asks || message.Role == chat.RoleUser && strings.HasPrefix(message.Text(), "Ask")
			answered = answered || message.Role == chat.RoleTool
		}
		if asks && !answered && len(request.Tools) > 0 {
			return toolCallResponse(chat.ToolCall{ID: "question", Name: "ask_user", Arguments: `{"questions":[{"question":"Which shelf?"}]}`}), nil
		}
		return completedTextResponse("done"), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	deliverables := r.activate(filepath.Join(firstPartyPackages, "deliverables"), "deliverables")
	knowledge := r.activate(filepath.Join(firstPartyPackages, "knowledgebase"), "knowledgebase")

	session := func(title string) string {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: title}}, fixtureCommandKey(title)).(*protocol.SessionInfo).ID
	}
	requireCompleted := func(runID, step string) {
		t.Helper()
		if run := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run; run.Outcome == nil || run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("%s: the Run ended as %+v", step, run.Outcome)
		}
	}
	conversation := session("Conversation")
	say := func(text string) {
		t.Helper()
		requireCompleted(r.runText(conversation, text, fixtureCommandKey(text)), text)
	}
	answer := func(runID, step string) {
		t.Helper()
		r.respond(replyTo(r.pendingRequest(runID, protocol.RequestQuestion), "B7"), fixtureCommandKey(step))
		requireCompleted(runID, step)
	}

	answered := r.runText(session("Answered"), "Ask for the shelf.", fixtureCommandKey("ask-answered"))
	restored := r.runText(session("Restored"), "Ask for the shelf.", fixtureCommandKey("ask-restored"))
	say("Both plugins run.")
	r.switchPlugin(deliverables, false, "disable-deliverables")
	say("Deliverables is off.")
	r.switchPlugin(deliverables, true, "enable-deliverables")
	say("Deliverables is on again.")
	answer(answered, "answer after the change")

	r = reopenPluginRuntime(t, r, &cfg)
	answer(restored, "answer after the restart")

	staged := stageCommandReplacement(t, r, knowledge, filepath.Join(firstPartyPackages, "knowledgebase"))
	r.must(delivery.PluginsSelect, selectStaged(staged.PluginInstallation), fixtureCommandKey("update-knowledgebase"))
	say("The knowledge base was just updated.")
}

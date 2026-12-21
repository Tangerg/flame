package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

const (
	reviewListMethod   = "io.github.tangerg.flame.examples/reviews.list"
	reviewUpdateMethod = "io.github.tangerg.flame.examples/reviews.update"
	resolveReview      = `{"id":"example-review","expectedRevision":1,"status":"resolved"}`
)

type reviewSnapshot struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
	Status   string `json:"status"`
}

type reviewPage struct {
	Reviews []reviewSnapshot `json:"reviews"`
}

type reviewOutcome struct {
	Type   string          `json:"type"`
	Review *reviewSnapshot `json:"review,omitzero"`
}

func reviewRequest(t *testing.T, installed *installedFixture, method, input string) protocol.CallPluginRequest {
	t.Helper()
	for _, c := range installed.Details.Contributions {
		if c.ID == "review-operations" {
			return installationCall(installed, c.ID, method, input)
		}
	}
	t.Fatal("installed Reviews package has no review-operations contribution")
	return protocol.CallPluginRequest{}
}

func readReview(r *poMCPRuntime, installed *installedFixture) reviewSnapshot {
	r.t.Helper()
	request := reviewRequest(r.t, installed, reviewListMethod, `{}`)
	page := pluginOutput[reviewPage](r, request, "")
	if len(page.Reviews) != 1 {
		r.t.Fatalf("expected a single review, got %+v", page.Reviews)
	}
	return page.Reviews[0]
}

func assertReviewCLIReply(t *testing.T, output []byte, expected any) {
	t.Helper()
	var reply protocol.PluginOutput
	if err := json.Unmarshal(output, &reply, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("CLI lost the structured business result: %s, %v", output, err)
	}
	actual, err := framevalue.ParseJSON(reply.Output)
	if want := generatedJSON(t, expected); err != nil || actual != want {
		t.Fatalf("CLI returned %q, want %s: %v", reply.Output, want.Bytes(), err)
	}
}

func reviewExamplePackage(t *testing.T) string {
	t.Helper()
	return reviewAuthorPackage(t, "reviews")
}

func reviewAuthorPackage(t *testing.T, name string) string {
	t.Helper()
	source := t.TempDir()
	if err := os.CopyFS(source, os.DirFS(fixturePath(name))); err != nil {
		t.Fatal(err)
	}
	authorPluginPackage(t, source)
	return source
}

func assertReviewCLIEntrances(t *testing.T, runtime *poMCPRuntime, installed *installedFixture, sessionID, runID string, expected, conflict any) {
	t.Helper()
	runCLI := pluginCLICommand(t, runtime)
	output := runCLI("sessions", "show", sessionID, "--json")
	var snapshot struct {
		Transcript []struct {
			RunID string `json:"runId"`
			Tool  *struct {
				Name   string `json:"name"`
				Result any    `json:"result"`
			} `json:"tool"`
		} `json:"transcript"`
	}
	if err := json.Unmarshal(output, &snapshot); err != nil {
		t.Fatal(err)
	}
	wantList := generatedJSON(t, expected)
	found := false
	for _, block := range snapshot.Transcript {
		if block.RunID == runID && block.Tool != nil && block.Tool.Name == "list_reviews" {
			if generatedJSON(t, block.Tool.Result) != wantList {
				t.Fatalf("CLI result = %+v, canonical result = %+v", block.Tool.Result, expected)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("CLI snapshot omitted the canonical backend read")
	}
	list := reviewRequest(t, installed, reviewListMethod, `{}`)
	read := []string{"plugins", "call", "--request", generatedJSON(t, list).String()}
	assertReviewCLIReply(t, runCLI(read...), expected)
	update := reviewRequest(t, installed, reviewUpdateMethod, resolveReview)
	write := []string{"plugins", "call", "--request", generatedJSON(t, update).String(), "--command-id", "cli_" + strings.Repeat("c", 32)}
	assertReviewCLIReply(t, runCLI(write...), conflict)
	assertReviewCLIReply(t, runCLI(write...), conflict)
	assertReviewCLIReply(t, runCLI(read...), expected)
}

func (r *poMCPRuntime) reviewApproval(runID string) protocol.RespondRunRequest {
	r.t.Helper()
	pending := r.pendingRequest(runID, protocol.RequestApproval)
	if prompt := pending.Options.Proposal; prompt == nil || !slices.Contains(prompt.Risk.Reasons, "externalTool") || prompt.Risk.Level != protocol.RiskHigh {
		r.t.Fatalf("MCP approval = %+v", prompt)
	}
	return decision(pending, protocol.DecisionAllow)
}

func TestReviewBackendUsesInstallationRunApprovalAndRecoveryOwners(t *testing.T) {
	cfg := testRuntimeConfig(t)
	var phase atomic.Int32
	phase.Store(1)
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("review"), nil
		}
		name, arguments := "reviews_list_reviews", `{}`
		if phase.Load() == 2 || phase.Load() == 4 {
			name, arguments = "reviews_update_review", `{"id":"example-review","expected_revision":1,"status":"resolved"}`
		}
		conversation := withoutDeferredCatalog(request)
		for _, part := range conversation[len(conversation)-1].Parts {
			if part.ToolResult != nil && part.ToolResult.Name == name {
				return completedTextResponse("observed"), nil
			}
		}
		call := loadToolsCall("provider-reused", name)
		for _, definition := range request.Tools {
			if definition.Name == name {
				call.Name, call.Arguments = name, arguments
			}
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	source := reviewExamplePackage(t)
	installed := poMCPActivate(r, source)
	if len(installed.Details.Diagnostics) != 0 || len(installed.Details.Servers) != 1 {
		t.Fatalf("example admission = %+v", installed.Selected)
	}
	server := installedServerKey(installed.ID, "reviews")
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Review example"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	start := func() string {
		t.Helper()
		step := phase.Load()
		return r.runText(session.ID, fmt.Sprintf("Review phase %d", step), fixtureCommandKey(fmt.Sprintf("start-%d", step)))
	}
	toolResult := func(runID, name string) protocol.Item {
		t.Helper()
		items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
		for _, item := range items.Data {
			if item.Body.Tool != nil && "reviews_"+item.Body.Tool.Name == name && item.Body.Structured != nil {
				return item
			}
		}
		t.Fatalf("missing %s result: %+v", name, items.Data)
		return protocol.Item{}
	}
	assertList := func(runID string, revision int64, status string) {
		t.Helper()
		item := toolResult(runID, "reviews_list_reviews")
		encoded := generatedJSON(t, item.Body.Structured).Bytes()
		var result reviewPage
		if err := json.Unmarshal(encoded, &result, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if len(result.Reviews) != 1 || result.Reviews[0].Revision != revision || result.Reviews[0].Status != status {
			t.Fatalf("backend read = %s", encoded)
		}
	}

	read := start()
	r.respond(r.reviewApproval(read), fixtureCommandKey("read-approved"))
	assertList(read, 1, "open")
	phase.Store(2)
	update := start()
	request := r.reviewApproval(update)
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	accepted := r.respond(request, fixtureCommandKey("update-approved"))
	item := toolResult(update, "reviews_update_review")
	if item.State != protocol.ItemSettled {
		t.Fatalf("update = %+v", item)
	}
	savedResult := item.Body.Structured
	encoded, err := json.Marshal(item.Body.Structured)
	if err != nil || !strings.Contains(string(encoded), `"revision":2`) || !strings.Contains(string(encoded), `"type":"updated"`) {
		t.Fatalf("canonical update = %s, %v", encoded, err)
	}
	replayed := r.invoke(delivery.RunsRespond, request, fixtureCommandKey("update-approved"))
	if replayed.Failure != nil || replayed.Events != nil || !reflect.DeepEqual(accepted, replayed.Value) {
		t.Fatal("lost acknowledgement replaced the accepted Run")
	}
	phase.Store(3)
	read = start()
	r.respond(r.reviewApproval(read), fixtureCommandKey("read-after-update"))
	assertList(read, 2, "resolved")
	phase.Store(4)
	stale := start()
	r.respond(r.reviewApproval(stale), fixtureCommandKey("stale-approved"))
	item = toolResult(stale, "reviews_update_review")
	encoded, err = json.Marshal(item.Body.Structured)
	if err != nil || item.State != protocol.ItemFailed || !strings.Contains(string(encoded), `"type":"revisionConflict"`) {
		t.Fatalf("stale update = %+v, %s, %v", item, encoded, err)
	}
	if item.Body.Problem == nil || item.Body.Problem.Code != protocol.ProblemToolFailed {
		t.Fatalf("known revision refusal lost its Tool failure classification: %+v", item.Body.Problem)
	}
	finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, stale), "").(*protocol.RunDetail).Run
	if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("known revision refusal became uncertain execution: %+v", finished)
	}
	assertReviewCLIEntrances(t, r, installed, session.ID, read, toolResult(read, "reviews_list_reviews").Body.Structured, item.Body.Structured)
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("disable"))
	if current := toolResult(update, "reviews_update_review"); !reflect.DeepEqual(current.Body.Structured, savedResult) {
		t.Fatal("withdrawal changed history")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	if current := toolResult(update, "reviews_update_review"); current.State != protocol.ItemSettled {
		t.Fatalf("withdrawn backend lost history: %+v", current)
	}
}

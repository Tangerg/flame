package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestInstalledToolEntryReachesDeclaredAnalyzerDependency(t *testing.T) {
	cfg := testRuntimeConfig(t)
	model := delegateRestartModel{chat.ModelFunc(analyzeReviewScript)}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)

	activate := func(source, key string) *protocol.PluginInstallation {
		t.Helper()
		installed := r.installAndInspect(source, "install-"+key)
		r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: true}, "enable-"+key)
		return r.pluginInstallation(installed.ID)
	}
	analyzer := activate(reviewAuthorPackage(t, "review-analyzer"), "analyzer")
	r.waitServerState(t.Context(), protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: analyzer.ID}, "analyzer", protocol.MCPServerConnected)
	reviews := activate(reviewExamplePackage(t), "reviews")
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: reviews.ID}, Name: "reviews"}
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })

	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Analyzer tool entry"}, "session").(*protocol.SessionInfo)
	runID := r.runText(session.ID, "Analyze the open review", "analyze-start", protocol.InterruptApproval)
	r.respond(r.reviewApproval(runID), "analyze-approved", protocol.InterruptApproval)

	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc}, "").(*protocol.Page[protocol.Item])
	var analysis protocol.Item
	found := false
	for _, item := range items.Data {
		if item.Body.Tool != nil && item.Body.Tool.Name == "analyze_review" && item.Body.Structured != nil {
			analysis, found = item, true
			break
		}
	}
	if !found || analysis.State != protocol.ItemSettled {
		t.Fatalf("analyzer Tool entry did not complete through its host grant: found=%t, %+v", found, analysis)
	}
	encoded, err := json.Marshal(analysis.Body.Structured)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Review struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"review"`
		Findings []struct {
			Code     string `json:"code"`
			ReviewID string `json:"review_id"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatal(err)
	}
	if result.Review.ID != "example-review" || result.Review.Status != "open" || len(result.Findings) != 1 {
		t.Fatalf("Tool entry lost the declared analyzer dependency: %s", encoded)
	}
	if result.Findings[0].Code != "unresolvedReview" || result.Findings[0].ReviewID != result.Review.ID {
		t.Fatalf("analyzer finding differs from the inspected review: %s", encoded)
	}
}

// analyzeReviewScript discovers and calls the installed analyzer tool, then
// finishes once its latest message carries the analyzer's result.
func analyzeReviewScript(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("analyzed"), nil
	}
	const name = "reviews_analyze_review"
	conversation := withoutDeferredCatalog(request)
	for _, part := range conversation[len(conversation)-1].Parts {
		if part.ToolResult != nil && part.ToolResult.Name == name {
			return completedTextResponse("observed"), nil
		}
	}
	call := deferredToolCall(request, "analyze-call", chat.ToolCall{ID: "analyze-call", Name: name, Arguments: `{}`})
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
}

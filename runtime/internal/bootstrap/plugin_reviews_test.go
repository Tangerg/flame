package bootstrap

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	runtimehttp "github.com/Tangerg/flame/runtime/internal/delivery/http"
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

func reviewRequest(t *testing.T, installed *protocol.PluginInstallation, method, input string) protocol.CallPluginRequest {
	t.Helper()
	for _, c := range installed.Selected.Contributions {
		if c.ID == "review-operations" {
			return installationCall(installed, c.ID, c.Contract, method, input)
		}
	}
	t.Fatal("installed Reviews package has no review-operations contribution")
	return protocol.CallPluginRequest{}
}

func readReview(r *poMCPRuntime, installed *protocol.PluginInstallation) reviewSnapshot {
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
	var reply protocol.CallPluginResponse
	if err := json.Unmarshal(output, &reply, json.RejectUnknownMembers(true)); err != nil || reply.Failure != nil {
		t.Fatalf("CLI lost the structured business result: %s, %v", output, err)
	}
	actual, err := framevalue.ParseJSON([]byte(reply.Output))
	if want := generatedJSON(t, expected); err != nil || actual != want {
		t.Fatalf("CLI returned %q, want %s: %v", reply.Output, want.Bytes(), err)
	}
}

func reviewExamplePackage(t *testing.T) string {
	return reviewAuthorPackage(t, ".", "reviews")
}

func reviewAuthorPackage(t *testing.T, project, executable string) string {
	t.Helper()
	source := t.TempDir()
	authorRoot := filepath.Join("..", "..", "..", "examples", "plugins", "reviews")
	copyProjectPackage(t, filepath.Join(authorRoot, project), source)
	if err := os.MkdirAll(filepath.Join(source, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(source, "bin", executable), "./cmd/"+executable)
	command.Dir = filepath.Join(authorRoot, "backend")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build review backend: %s, %v", output, err)
	}
	authorPluginPackage(t, source)
	return source
}

func reviewCLICommand(t *testing.T, runtime *poMCPRuntime) (func(...string) []byte, func()) {
	t.Helper()
	invoke, closeCLI := reviewCLIInvocation(t, runtime)
	return func(arguments ...string) []byte {
		t.Helper()
		output, stderr, err := invoke(arguments...)
		if err != nil {
			t.Fatalf("CLI %s: %s, %s, %v", strings.Join(arguments[:min(2, len(arguments))], " "), output, stderr, err)
		}
		return output
	}, closeCLI
}

func reviewCLIInvocation(t *testing.T, runtime *poMCPRuntime) (func(...string) ([]byte, []byte, error), func()) {
	t.Helper()
	directory := t.TempDir()
	executable := filepath.Join(directory, "flame")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", executable, ".")
	build.Dir = filepath.Join("..", "..", "..", "apps", "cli")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %s, %v", output, err)
	}
	discovery := runtime.must(delivery.RuntimeDiscover, struct{}{}, "").(*protocol.DiscoverResponse)
	server, err := runtimehttp.NewServer(runtimehttp.Config{
		Endpoint: runtime.Endpoint(), PluginControl: runtime.PluginControl(), Addr: "127.0.0.1:0", ServerInfo: discovery.ServerInfo, Authentication: mustLocalToken(t, "review-acceptance-token"),
	})
	if err != nil {
		t.Fatal(err)
	}
	remote := httptest.NewServer(server.Handler())
	closeCLI := sync.OnceFunc(func() {
		remote.Close()
		_ = server.Close()
	})
	t.Cleanup(closeCLI)
	config := filepath.Join(directory, "config.yaml")
	if err := os.WriteFile(config, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runCLI := func(arguments ...string) ([]byte, []byte, error) {
		t.Helper()
		command := exec.CommandContext(t.Context(), executable, append([]string{"--config", config, "--runtime-url", remote.URL}, arguments...)...)
		command.Dir = directory
		command.Env = append(os.Environ(), "FLAME_HOME="+filepath.Join(directory, "home"), "FLAME_RUNTIME_TOKEN=review-acceptance-token")
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		return output, stderr.Bytes(), err
	}
	return runCLI, closeCLI
}

func assertReviewCLIEntrances(t *testing.T, runtime *poMCPRuntime, installed *protocol.PluginInstallation, sessionID, runID string, expected, conflict any) {
	t.Helper()
	runCLI, closeCLI := reviewCLICommand(t, runtime)
	defer closeCLI()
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
		if block.RunID == runID && block.Tool != nil && block.Tool.Name == "reviews_list_reviews" {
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

func (r *poMCPRuntime) reviewApproval(runID string) protocol.ResumeRunRequest {
	r.t.Helper()
	pending := r.pendingInterrupt(runID, protocol.InterruptApproval)
	if prompt := pending.Payload; prompt == nil || prompt.Cause != protocol.ApprovalCauseExternalTool || prompt.Risk != protocol.ApprovalRiskHigh {
		r.t.Fatalf("MCP approval = %+v", prompt)
	}
	return approveInterrupt(runID, pending.ItemID)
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
		return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, &chat.ResponseMetadata{Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1}})
	})}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	source := reviewExamplePackage(t)
	installed := poMCPActivate(r, source)
	if len(installed.Selected.Diagnostics) != 0 || len(installed.Selected.Servers) != 1 {
		t.Fatalf("example admission = %+v", installed.Selected)
	}
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Review example"}, "session").(*protocol.Session)
	start := func() string {
		t.Helper()
		step := phase.Load()
		return r.runText(session.ID, fmt.Sprintf("Review phase %d", step), fmt.Sprintf("start-%d", step), protocol.InterruptApproval)
	}
	toolResult := func(runID, name string) protocol.Item {
		t.Helper()
		items := r.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: runID}}, "").(*protocol.ListItemsResponse)
		for _, item := range items.Data {
			if item.Tool != nil && item.Tool.Name == name && item.Tool.Result != nil {
				return item
			}
		}
		t.Fatalf("missing %s result: %+v", name, items.Data)
		return protocol.Item{}
	}
	assertList := func(runID string, revision int64, status string) {
		t.Helper()
		item := toolResult(runID, "reviews_list_reviews")
		encoded := generatedJSON(t, item.Tool.Result).Bytes()
		var result reviewPage
		if err := json.Unmarshal(encoded, &result, json.RejectUnknownMembers(true)); err != nil {
			t.Fatal(err)
		}
		if len(result.Reviews) != 1 || result.Reviews[0].Revision != revision || result.Reviews[0].Status != status {
			t.Fatalf("backend read = %s", encoded)
		}
	}

	read := start()
	r.resumeRun(r.reviewApproval(read), "read-approved", protocol.InterruptApproval)
	assertList(read, 1, "open")
	phase.Store(2)
	update := start()
	request := r.reviewApproval(update)
	r = reopenPluginRuntime(t, r, &cfg)
	r.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	accepted := r.resumeRun(request, "update-approved", protocol.InterruptApproval)
	item := toolResult(update, "reviews_update_review")
	if item.Status != protocol.ItemStatusCompleted {
		t.Fatalf("update = %+v", item)
	}
	savedResult := item.Tool.Result
	encoded, err := json.Marshal(item.Tool.Result)
	if err != nil || !strings.Contains(string(encoded), `"revision":2`) || !strings.Contains(string(encoded), `"type":"updated"`) {
		t.Fatalf("canonical update = %s, %v", encoded, err)
	}
	replayed := r.invoke(delivery.RunsResume, request, "update-approved", protocol.InterruptApproval)
	if replayed.Failure != nil || replayed.Events != nil || !reflect.DeepEqual(accepted, replayed.Value) {
		t.Fatal("lost acknowledgement replaced the accepted Run")
	}
	phase.Store(3)
	read = start()
	r.resumeRun(r.reviewApproval(read), "read-after-update", protocol.InterruptApproval)
	assertList(read, 2, "resolved")
	phase.Store(4)
	stale := start()
	r.resumeRun(r.reviewApproval(stale), "stale-approved", protocol.InterruptApproval)
	item = toolResult(stale, "reviews_update_review")
	encoded, err = json.Marshal(item.Tool.Result)
	if err != nil || item.Status != protocol.ItemStatusIncomplete || !strings.Contains(string(encoded), `"type":"revisionConflict"`) {
		t.Fatalf("stale update = %+v, %s, %v", item, encoded, err)
	}
	if item.Error == nil || item.Error.Type != protocol.ProblemToolFailed {
		t.Fatalf("known revision refusal lost its Tool failure classification: %+v", item.Error)
	}
	finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: stale}, "").(*protocol.RunRef)
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("known revision refusal became uncertain execution: %+v", finished)
	}
	assertReviewCLIEntrances(t, r, installed, session.ID, read, toolResult(read, "reviews_list_reviews").Tool.Result, item.Tool.Result)
	r.must(delivery.PluginsSetEnablement, protocol.SetPluginEnablementRequest{InstallationID: installed.ID, Enabled: false}, "disable")
	if current := toolResult(update, "reviews_update_review"); !reflect.DeepEqual(current.Tool.Result, savedResult) {
		t.Fatal("withdrawal changed history")
	}
	r = reopenPluginRuntime(t, r, &cfg)
	if current := toolResult(update, "reviews_update_review"); current.Status != protocol.ItemStatusCompleted {
		t.Fatalf("withdrawn backend lost history: %+v", current)
	}
}

package bootstrap

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func reviewRuntimePackage(t *testing.T, fixture string) string {
	t.Helper()
	directory := t.TempDir()
	executable := filepath.Join(directory, "reviews.test")
	build := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", executable, ".")
	build.Dir = filepath.Join("..", "..", "..", "examples", "plugins", "reviews", "backend", "cmd", "reviews")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build review backend: %s, %v", output, err)
	}
	logPath := filepath.Join(directory, "backend.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })
	// The backend checks its receipts after Runtime closes the relay in cleanup.
	command := exec.Command(executable, "-test.run=^"+fixture+"$", "-test.timeout=180s")
	command.Dir = directory
	command.Env = append(os.Environ(), "FLAME_TEST_REVIEWS_RUNTIME_DATA="+filepath.Join(directory, "private"))
	command.Stderr = log
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	type readiness struct {
		address string
		err     error
	}
	ready := make(chan readiness, 1)
	done := make(chan error, 1)
	go func() {
		reader := bufio.NewReader(io.TeeReader(output, log))
		line, err := reader.ReadString('\n')
		ready <- readiness{strings.TrimSpace(line), err}
		_, readErr := io.Copy(io.Discard, reader)
		done <- errors.Join(readErr, command.Wait())
	}()
	t.Cleanup(func() {
		_ = input.Close()
		select {
		case err := <-done:
			if err != nil {
				output, _ := os.ReadFile(logPath)
				t.Errorf("review backend failed: %s, %v", output, err)
			}
		case <-time.After(lifecycleWaitBudget(t)):
			_ = command.Process.Kill()
			<-done
			t.Error("review backend did not finish its private-state assertions")
		}
	})
	select {
	case status := <-ready:
		if status.err != nil || !strings.HasPrefix(status.address, "127.0.0.1:") {
			t.Fatalf("review backend did not publish its address: %s, %v", status.address, status.err)
		}
		source := reviewExamplePackage(t)
		instrumentBackend(t, source, func(id, _ string) map[string]any {
			return relayBackend(id, status.address)
		})
		return source
	case <-t.Context().Done():
		t.Fatal(t.Context().Err())
		return ""
	}
}

func TestReviewReceiptHistoryMatchesModelToolAndExecutableCLI(t *testing.T) {
	source := reviewRuntimePackage(t, "TestReceiptHistoryRuntimeFixture")
	runtime, installed := openReviewRefusalRuntime(t, source)
	before := readReview(runtime, installed)
	runCLI, closeCLI := reviewCLICommand(t, runtime)
	defer closeCLI()

	key := "cli_" + strings.Repeat("d", 32)
	malformed := reviewRequest(t, installed, reviewUpdateMethod, `{"id":"`+strings.Repeat("x", 129)+`","expectedRevision":1,"status":"resolved"}`)
	refused := runtime.invoke(delivery.PluginsCall, malformed, key)
	if !errors.Is(refused.Failure, protocol.ErrInvalidParams) || refused.Value != nil {
		t.Fatalf("malformed input entered command execution: %+v", refused)
	}
	for _, scenario := range []struct{ key, input, toolInput, outcome string }{
		{key, `{"id":"missing-history-review","expectedRevision":1,"status":"resolved"}`, `{"id":"missing-history-review","expected_revision":1,"status":"resolved"}`, "notFound"},
		{"cli_" + strings.Repeat("e", 32), `{"id":"example-review","expectedRevision":0,"status":"resolved"}`, `{"id":"example-review","expected_revision":0,"status":"resolved"}`, "invalidUpdate"},
	} {
		assertReviewToolRefusal(t, runtime, scenario.toolInput, scenario.outcome)
		request := reviewRequest(t, installed, reviewUpdateMethod, scenario.input)
		args := []string{"plugins", "call", "--request", generatedJSON(t, request).String(), "--command-id", scenario.key}
		want := reviewOutcome{Type: scenario.outcome}
		assertReviewCLIReply(t, runCLI(args...), want)
		assertReviewCLIReply(t, runCLI(args...), want)
		if got := pluginOutput[reviewOutcome](runtime, request, scenario.key); *got != want {
			t.Fatalf("Go replay of %s = %+v", scenario.outcome, got)
		}
		if after := readReview(runtime, installed); after != before {
			t.Fatalf("%s changed the private review: %+v", scenario.outcome, after)
		}
	}
}

func openReviewRefusalRuntime(t *testing.T, source string) (*poMCPRuntime, *protocol.PluginInstallation) {
	t.Helper()
	const toolName = "reviews_update_review"
	client, err := chatclient.New(delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 || toolResultNamed(request, toolName) != nil {
			return completedTextResponse("observed the business refusal"), nil
		}
		for _, message := range request.Messages {
			if message.Role == chat.RoleUser {
				call := chat.ToolCall{ID: "review-call", Name: toolName, Arguments: message.Text()}
				return toolCallResponse(deferredToolCall(request, "review-discovery", call)), nil
			}
		}
		return nil, errors.New("missing review update input")
	})})
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = testChatResolver(client)
	runtime := poMCPOpen(t, cfg)
	installed := poMCPActivate(runtime, source)
	server := protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "reviews"}
	runtime.poMCPTools(&server, func(tools []protocol.MCPTool) bool { return len(tools) == 3 })
	return runtime, installed
}

func assertReviewToolRefusal(t *testing.T, runtime *poMCPRuntime, arguments, outcome string) {
	t.Helper()
	const toolName = "reviews_update_review"
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "Receipt history"}, "session-"+outcome).(*protocol.Session)
	runID := runtime.runText(session.ID, arguments, "run-"+outcome)
	finished := runtime.must(delivery.RunsGet, protocol.GetRunRequest{RunID: runID}, "").(*protocol.RunRef)
	if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed {
		t.Fatalf("known history refusal became uncertain execution: %+v", finished)
	}
	items := runtime.must(delivery.ItemsList, protocol.ListItemsRequest{Scope: protocol.ItemListScope{Type: protocol.ItemScopeRun, RunID: runID}}, "").(*protocol.ListItemsResponse)
	want := generatedJSON(t, reviewOutcome{Type: outcome})
	calls := 0
	for _, item := range items.Data {
		if item.Tool == nil || item.Tool.Name != toolName {
			continue
		}
		calls++
		actual := generatedJSON(t, item.Tool.Result)
		if actual != want || item.Status != protocol.ItemStatusIncomplete || item.Error == nil || item.Error.Type != protocol.ProblemToolFailed {
			t.Fatalf("Tool lost its history facts/classification: %+v", item)
		}
	}
	if calls != 1 {
		t.Fatalf("expected one original history-refused Tool, got %d", calls)
	}
}

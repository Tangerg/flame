package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/extension"
	plugincontract "github.com/Tangerg/flame/packages/go-sdk/plugin/contract"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/packages/go-sdk/runoutcome"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"

	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestGitHubInstalledSecretLifecycleAndModelWritesShareThePublishedOwner(t *testing.T) {
	script := &githubRefusalScript{t: t}
	script.name.Store("")
	script.arguments.Store(`{"repository":"../private","number":42}`)
	script.refusalText.Store("")
	model := delegateRestartModel{chat.ModelFunc(script.Call)}
	client, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = testChatResolver(client)
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "github"))
	if len(installed.Selected.Diagnostics) != 0 {
		t.Fatalf("GitHub release diagnostics: %+v", installed.Selected.Diagnostics)
	}
	for _, input := range []protocol.PluginInput{
		{ID: "token", Secret: true, Server: "github", Target: protocol.PluginInputEnvironment, Key: "GITHUB_TOKEN"},
		{ID: "review-checks", Server: "github", Target: protocol.PluginInputEnvironment, Key: "GITHUB_REVIEW_CHECKS"},
		{ID: "webhook-port", Server: "github", Target: protocol.PluginInputEnvironment, Key: "GITHUB_WEBHOOK_PORT"},
		{ID: "webhook-secret", Secret: true, Server: "github", Target: protocol.PluginInputEnvironment, Key: "GITHUB_WEBHOOK_SECRET"},
	} {
		if !slices.Contains(installed.Selected.Inputs, input) {
			t.Fatalf("GitHub input %q is invalid: %+v", input.ID, installed.Selected.Inputs)
		}
	}
	server := &protocol.MCPServerID{Origin: protocol.MCPOrigin{Type: protocol.MCPOriginInstallation, InstallationID: installed.ID}, Name: "github"}
	ready := func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "get_issue" }) && slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "create_issue" })
	}
	r.poMCPTools(server, ready)
	configure := func(value *string, key string) *protocol.PluginInstallation {
		t.Helper()
		change := protocol.PluginValueChange{Type: protocol.PluginValueClear}
		if value != nil {
			change = protocol.PluginValueChange{Type: protocol.PluginValueSet, Value: value}
		}
		r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{InstallationID: installed.ID, Digest: installed.Selected.Digest, ValueChanges: map[string]protocol.PluginValueChange{"token": change}}, key)
		return r.pluginInstallation(installed.ID)
	}
	token := "private-github-installation-fixture-token"
	configured := configure(&token, "configure-github-token")
	encoded, err := json.Marshal(configured)
	if err != nil || strings.Contains(string(encoded), token) || configured.InputStates["token"].Type != protocol.PluginInputConfigured {
		t.Fatalf("secret inspection leaked or lost presence: %s, %v", encoded, err)
	}
	r.poMCPTools(server, ready)
	empty := ""
	configure(&empty, "configure-empty-github-token")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerFailed)
	cleared := configure(nil, "clear-github-token")
	if cleared.InputStates["token"].Type != protocol.PluginInputUnset {
		t.Fatal("clearing the credential did not restore explicit public access")
	}
	tools := r.poMCPTools(server, ready)
	for _, tool := range tools {
		if tool.Name == "get_issue" {
			script.name.Store(tool.ModelName)
		}
	}
	if script.name.Load().(string) == "" {
		t.Fatal("installed GitHub Tool is missing")
	}
	contracts, err := plugincontract.ParseCapability([]byte(testsupport.GitHubCapabilityJSON))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, method, key, code, prompt string
		input                           any
	}{
		{"get_issue", testsupport.GitHubGetIssueV1Method, "", "invalid_resource", "Inspect the requested issue.", testsupport.GitHubGetIssueV1InputWireIssueInput{Repository: "../private", Number: generatedNumber(t, "42")}},
		{"create_issue", testsupport.GitHubCreateIssueV1Method, "github-create-without-token", "credential_required", "Create the requested issue.", testsupport.GitHubCreateIssueInput{Repository: "owner/repo", Title: "Requested issue"}},
	} {
		for _, tool := range tools {
			if tool.Name == test.name {
				script.name.Store(tool.ModelName)
			}
		}
		input, err := framevalue.EncodeJSON(test.input)
		if err != nil {
			t.Fatal(err)
		}
		script.arguments.Store(input.String())
		script.refusalText.Store("")
		request := protocol.CallPluginRequest{
			Route: protocol.PluginCallRoute{
				InstallationID: installed.ID,
				Digest:         installed.Selected.Digest,
				Contribution:   "github-operations",
				Contract:       contracts.Identity().String(),
				Method:         test.method,
				Target:         framecall.Target{Scope: extension.ScopeInstallation, Reference: installed.ID},
			},
			Input: input.String(),
		}
		typed := r.must(delivery.PluginsCall, request, test.key).(*protocol.CallPluginResponse)
		if typed.Failure == nil || typed.Failure.Code != test.code {
			t.Fatalf("typed %s bypassed admission: %+v", test.name, typed)
		}
		if test.key != "" {
			replay := r.must(delivery.PluginsCall, request, test.key).(*protocol.CallPluginResponse)
			if replay.Failure == nil || replay.Failure.Code != typed.Failure.Code || replay.Failure.Message != typed.Failure.Message {
				t.Fatalf("installed original refusal was not recoverable: %+v", replay)
			}
		}
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: "GitHub " + test.name}, "github-session-"+test.name).(*protocol.Session)
		run := r.Endpoint().Invoke(t.Context(), delivery.RunsStart, protocol.StartRunRequest{SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: test.prompt}}}, protocol.CallMetadata{IdempotencyKey: "github-run-" + test.name, RequestMeta: protocol.RequestMeta{ProtocolVersion: new(protocol.Version)}})
		if run.Failure != nil {
			t.Fatal(run.Failure)
		}
		for _, err := range run.Events {
			if err != nil {
				t.Fatal(err)
			}
		}
		started := run.Value.(*protocol.StartRunResponse)
		finished := r.must(delivery.RunsGet, protocol.GetRunRequest{RunID: started.RunID}, "").(*protocol.RunRef)
		if finished.Outcome == nil || finished.Outcome.Type != runoutcome.Completed || script.refusalText.Load().(string) != typed.Failure.Message {
			t.Fatalf("installed typed/Tool %s refusal diverged: outcome=%+v typed=%+v model=%s", test.name, finished.Outcome, typed.Failure, script.refusalText.Load())
		}
	}
}

// githubRefusalScript discovers and calls the installed GitHub tool the test
// names, with the arguments it sets, and keeps the refusal text the tool returns.
type githubRefusalScript struct {
	t                            *testing.T
	name, arguments, refusalText atomic.Value
}

func (s *githubRefusalScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("github fixture"), nil
	}
	target := s.name.Load().(string)
	if result := toolResultNamed(request, target); result != nil {
		if !result.IsError || len(result.Output.Content) != 1 {
			s.t.Error("installed read lost its known refusal")
		} else {
			s.refusalText.Store(result.Output.Content[0].Text)
		}
		return completedTextResponse("resource refused"), nil
	}
	call := deferredToolCall(request, "discover-github", chat.ToolCall{ID: "github-" + target, Name: target, Arguments: s.arguments.Load().(string)})
	message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
	return chat.NewResponse(&chat.Output{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil)
}

// toolResultNamed returns the first result of the named tool in the request.
func toolResultNamed(request *chat.Request, name string) *chat.ToolResult {
	for _, message := range request.Messages {
		for _, part := range message.Parts {
			if part.ToolResult != nil && part.ToolResult.Name == name {
				return part.ToolResult
			}
		}
	}
	return nil
}

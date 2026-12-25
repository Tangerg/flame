package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func TestGitHubInstalledSecretLifecycleAndModelWritesShareThePublishedOwner(t *testing.T) {
	script := &githubRefusalScript{t: t}
	script.name.Store("")
	script.arguments.Store("")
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
	if len(installed.Details.Diagnostics) != 0 {
		t.Fatalf("GitHub release diagnostics: %+v", installed.Details.Diagnostics)
	}
	for _, input := range []protocol.PluginInput{
		{ID: "token", Secret: true, ServerID: "github", Key: "GITHUB_TOKEN"},
		{ID: "review-checks", ServerID: "github", Key: "GITHUB_REVIEW_CHECKS"},
		{ID: "webhook-port", ServerID: "github", Key: "GITHUB_WEBHOOK_PORT"},
		{ID: "webhook-secret", Secret: true, ServerID: "github", Key: "GITHUB_WEBHOOK_SECRET"},
	} {
		if !slices.ContainsFunc(installed.Details.Inputs, func(declared protocol.PluginInput) bool {
			input.PluginLabel = declared.PluginLabel
			return reflect.DeepEqual(declared, input)
		}) {
			t.Fatalf("GitHub input %q is invalid: %+v", input.ID, installed.Details.Inputs)
		}
	}
	server := new(installedServerKey(installed.ID, "github"))
	ready := func(tools []protocol.MCPTool) bool {
		return slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "get_issue" }) && slices.ContainsFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == "create_issue" })
	}
	r.poMCPTools(server, ready)
	configure := func(value *string, key string) *installedFixture {
		t.Helper()
		change := protocol.SecretEdit{Op: protocol.SecretClear}
		if value != nil {
			change = protocol.SecretEdit{Op: protocol.SecretSet, Value: value}
		}
		r.must(delivery.PluginsConfigure, protocol.ConfigurePluginRequest{ReleaseID: protocol.ReleaseID{InstallationID: installed.ID, Release: installed.Selected.Digest}, Version: r.installation(installed.ID).Version, Inputs: map[string]protocol.SecretEdit{"token": change}}, key)
		return r.pluginInstallation(installed.ID)
	}
	token := "private-github-installation-fixture-token"
	configured := configure(&token, "configure-github-token")
	encoded, err := json.Marshal(configured)
	if err != nil || strings.Contains(string(encoded), token) || configured.Inputs["token"].State != protocol.PluginInputConfigured {
		t.Fatalf("secret inspection leaked or lost presence: %s, %v", encoded, err)
	}
	r.poMCPTools(server, ready)
	empty := ""
	configure(&empty, "configure-empty-github-token")
	waitCallContributorState(t, r, installed.ID, protocol.MCPServerFailed)
	cleared := configure(nil, fixtureCommandKey("clear-github-token"))
	if cleared.Inputs["token"].State != protocol.PluginInputUnset {
		t.Fatal("clearing the credential did not restore explicit public access")
	}
	tools := r.poMCPTools(server, ready)
	makeRequest := installedCapabilityRequests(t, installed, "github-operations")
	for _, test := range []struct {
		name, method, key, code, prompt string
		input                           any
	}{
		{"list_issues", testsupport.GitHubListIssuesV1Method, "", "invalid_resource", "List open issues.", testsupport.GitHubListIssuesV1Input{Repository: "../private"}},
		{"get_issue", testsupport.GitHubGetIssueV1Method, "", "invalid_resource", "Inspect the requested issue.", testsupport.GitHubGetIssueV1Input{Repository: "../private", Number: generatedNumber(t, "42")}},
		{"create_issue", testsupport.GitHubCreateIssueV1Method, "github-create-without-token", "credential_required", "Create the requested issue.", testsupport.GitHubCreateIssueV1Input{Repository: "owner/repo", Title: "Requested issue"}},
	} {
		index := slices.IndexFunc(tools, func(tool protocol.MCPTool) bool { return tool.Name == test.name })
		if index < 0 || tools[index].ModelName == "" {
			t.Fatalf("installed GitHub Tool %s is missing", test.name)
		}
		script.name.Store(tools[index].ModelName)
		request := makeRequest(test.method, test.input)
		script.arguments.Store(string(request.Input))
		script.refusalText.Store("")
		typed := r.pluginRefusal(request, test.key)
		if typed.Code != test.code {
			t.Fatalf("typed %s bypassed admission: %+v", test.name, typed)
		}
		if test.key != "" {
			replay := r.pluginRefusal(request, test.key)
			if replay.Code != typed.Code || replay.Message != typed.Message {
				t.Fatalf("installed original refusal was not recoverable: %+v", replay)
			}
		}
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "GitHub " + test.name}}, fixtureCommandKey("github-session-"+test.name)).(*protocol.SessionInfo)
		runID := r.runText(session.ID, test.prompt, fixtureCommandKey("github-run-"+test.name))
		finished := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if finished.Outcome == nil || finished.Outcome.Kind != runoutcome.Completed || script.refusalText.Load().(string) != typed.Message {
			t.Fatalf("installed typed/Tool %s refusal diverged: outcome=%+v typed=%+v model=%s", test.name, finished.Outcome, typed, script.refusalText.Load())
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
	return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
}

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

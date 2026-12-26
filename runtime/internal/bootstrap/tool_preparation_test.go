package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
)

func TestPlanWorkflowAuthoringAndWithdrawal(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	var phase atomic.Int32
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		for _, tool := range request.Tools {
			if tool.Name == "set_plan" {
				if phase.Load() == 2 {
					return nil, errors.New("withdrawn plan author is still advertised")
				}
				if phase.CompareAndSwap(0, 1) {
					message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: "author-plan", Name: tool.Name, Arguments: `{"steps":[{"description":"inspect original source","status":"in_progress"}]}`}))
					return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
				}
			}
		}
		if phase.Load() == 0 {
			return nil, errors.New("selected plan author not advertised")
		}
		return completedTextResponse("finish"), nil
	})
	host, api, _ := openProtocolRuntime(t, model)
	r := &poMCPRuntime{t: t, Instance: host, api: api}
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "plans"))
	r.requireIdleBackend(installed.ID)
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home)}})
	if err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		start, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "plan"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "plan author")
		terminal, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, start.RunID))
		if err != nil || terminal.Run.Outcome == nil || terminal.Run.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("run=%+v, %v", terminal, err)
		}
	}
	run()
	r.awaitBackend(installed.ID, protocol.BackendRunning)
	var issued string
	read := func() {
		t.Helper()
		info, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
		if err != nil {
			t.Fatal(err)
		}
		current := info.Current.Plan
		if current == nil || current.Version == "" || (issued != "" && current.Version != issued) || current.Author.InstallationID != installed.ID || len(current.Steps) != 1 || current.Steps[0].Description != "inspect original source" {
			t.Fatalf("current plan=%+v", current)
		}
		issued = current.Version
	}
	read()
	r.must(delivery.PluginsSetEnablement, r.enablement(installed.ID, false), fixtureCommandKey("withdraw-plan"))
	phase.Store(2)
	run()
	read()
}

func TestProtocolPreservesToolPreparationFailuresAcrossRestart(t *testing.T) {
	home := disttest.TempDirectory(t)
	t.Setenv("FLAME_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, ".flame"), 0o700); err != nil {
		t.Fatal(err)
	}
	hooks := `{"hooks":[{"event":"PreToolUse","matcher":"shell","command":"printf '%s' '{\"decision\":\"allow\",\"rewriteArguments\":\"[]\"}'"}]}`
	if err := os.WriteFile(filepath.Join(home, ".flame", "hooks.json"), []byte(hooks), 0o600); err != nil {
		t.Fatal(err)
	}
	script := &preparationFailureScript{}
	model := delegateRestartModel{chat.ModelFunc(script.Call)}
	host, api, _ := openProtocolRuntime(t, model)
	ctx := t.Context()
	activateHookProvider(t, api)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "tool preparation failure",
	}})
	if err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Try the tool twice, then explain the error."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "tool preparation failures")
	finished, err := api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed || script.calls.Load() != 3 {
		diagnostic, _ := json.Marshal(finished)
		t.Fatalf("preparation failure stopped continuation: calls=%d, run=%s, error=%v", script.calls.Load(), diagnostic, err)
	}
	before := script.observed.Load()
	if before == nil || len(*before) != 2 || !(*before)[0].IsError || !(*before)[1].IsError {
		t.Fatalf("model did not receive both preparation failures: %+v", before)
	}
	if _, err := os.Stat(filepath.Join(home, "tool-executed")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected Tool executed: %v", err)
	}
	snapshot, err := api.query[*protocol.SessionView](ctx, "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	failedTools := 0
	for _, item := range snapshot.Items.Data {
		if item.Kind != protocol.ItemTool {
			continue
		}
		if item.State != protocol.ItemFailed || item.Body.Problem == nil || item.Body.Tool == nil || item.Body.Tool.Name != "shell" {
			t.Fatalf("preparation failure lost its Tool Item: %+v", item)
		}
		failedTools++
	}
	if failedTools != 2 {
		t.Fatalf("failed Tool Items = %d, want 2", failedTools)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	_, api, _ = openProtocolRuntime(t, model)
	requireRestoredSession(t, ctx, api, *snapshot)
	_, events, err = api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Explain the prior preparation failures."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "recovered preparation failures")
	if script.calls.Load() != 4 || !reflect.DeepEqual(before, script.recovered.Load()) {
		prior, _ := json.Marshal(before)
		after, _ := json.Marshal(script.recovered.Load())
		t.Fatalf("preparation results changed across restart: calls=%d, before=%s, after=%s", script.calls.Load(), prior, after)
	}
}

// preparationFailureScript proposes two shell calls the hook makes unexecutable,
// then records the tool results its third call observed and the fourth call,
// after restart, recovered.
type preparationFailureScript struct {
	calls               atomic.Int32
	observed, recovered atomic.Pointer[[]chat.ToolResult]
}

func (s *preparationFailureScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	call := s.calls.Add(1)
	switch call {
	case 3:
		results := clonedToolResults(request.Messages)
		s.observed.Store(&results)
	case 4:
		results := clonedToolResults(request.Messages)
		s.recovered.Store(&results)
	}
	message := chat.NewAssistantMessage(chat.NewTextPart("The hook prevented execution."))
	finish := chat.FinishReasonStop
	if call < 3 {
		message = chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: fmt.Sprintf("shell_prepare_%d", call), Name: "shell",
			Arguments: `{"command":"touch tool-executed","description":"Mark tool execution"}`,
		}))
		finish = chat.FinishReasonToolCalls
	}
	return chat.NewResponse(&message, finish, &chat.ResponseMetadata{
		Model: "claude-test", Usage: &chat.Usage{InputTokens: 2, OutputTokens: 1},
	})
}

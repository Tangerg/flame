package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

// A script sees the Run's read-only Tools under the Run's admission, the model
// sees only what the script returns, and script reads grant no write authority.
func TestRunScriptReadsOnlyThroughRunAdmission(t *testing.T) {
	const source = `
const reads = await Promise.allSettled(["alpha.txt", "beta.txt"].map((path) => tools.read({ path })));
return reads.map((read) => read.status === "fulfilled" ? read.value.content.trim().split(" ").length : read.reason.status);`
	var turns []string
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		results := map[string]*chat.ToolResult{}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil {
					results[part.ToolResult.ID] = part.ToolResult
				}
			}
		}
		var call chat.ToolCall
		switch len(results) {
		case 0:
			arguments, err := json.Marshal(map[string]any{"summary": "Count note words", "script": source, "tools": []string{"read"}})
			if err != nil {
				return nil, err
			}
			call = chat.ToolCall{ID: "script", Name: string(builtin.RunScript), Arguments: string(arguments)}
		case 1:
			text, _ := results["script"].Output.Text()
			turns = append(turns, text)
			call = chat.ToolCall{ID: "edit", Name: "edit", Arguments: `{"path":"alpha.txt","old_string":"first","new_string":"changed"}`}
		default:
			text, _ := results["edit"].Output.Text()
			turns = append(turns, fmt.Sprintf("%t %s", results["edit"].IsError, text))
			return completedTextResponse("done"), nil
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(call))
		return &chat.Response{Message: &message, FinishReason: chat.FinishReasonToolCalls}, nil
	})
	_, runtime, ctx, home := newSessionStateE2ERuntime(t, model)
	activateWorkflow(runtime, filepath.Join(firstPartyPackages, "code-mode"), "script-engine", codemode.Reference, "code-mode")
	api := runtime.api
	for name, text := range map[string]string{"alpha.txt": "first secret line", "beta.txt": "second secret"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, api, home), Title: "script"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.command[*protocol.Rule](ctx, "rules.put", protocol.PutRuleRequest{Spec: protocol.RuleSpec{
		RuleScope: protocol.RuleScope{Scope: protocol.ApprovalRuleScopeSession, ScopeID: session.ID},
		Tool:      reviewedBuiltin(t, api, builtin.Read), Subject: protocol.MatchSubject{Kind: protocol.ApprovalSubjectExact, Field: protocol.MatchPath, WorkspaceID: session.WorkspaceID, Value: "beta.txt"}, Decision: protocol.ApprovalRuleDecisionDeny,
	}}); err != nil {
		t.Fatal(err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "count"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "script")

	want := []string{`[3,"rejected"]` + "\n\nTool calls: 1 succeeded, 1 rejected."}
	if len(turns) != 2 || turns[0] != want[0] || !strings.HasPrefix(turns[1], "true ") || strings.Contains(turns[0], "secret") {
		t.Fatalf("model observed %q", turns)
	}
	if content, err := os.ReadFile(filepath.Join(home, "alpha.txt")); err != nil || string(content) != "first secret line" {
		t.Fatalf("alpha.txt = %q, %v", content, err)
	}
	result := recordedScriptResult(t, ctx, api, started.RunID)
	var calls []string
	for _, call := range result.Calls {
		calls = append(calls, fmt.Sprintf("%s %s %t", call.Tool, call.Status, call.Result != nil))
	}
	if result.Status != builtin.ScriptCompleted || strings.Join(calls, "; ") != "read succeeded true; read rejected false" {
		t.Fatalf("script record = %+v", result)
	}
}

func recordedScriptResult(t *testing.T, ctx context.Context, api *protocolFixture, runID string) builtin.ScriptResult {
	t.Helper()
	items, err := api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: getRunRequest(t, api, runID).SessionKey, RunID: runID, Order: protocol.ItemOrderAsc})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(items.Data, func(item protocol.Item) bool {
		return item.Body.Tool != nil && item.Body.Tool.Name == string(builtin.RunScript)
	})
	if index < 0 {
		t.Fatalf("run %s has no run_script item", runID)
	}
	body := items.Data[index].Body
	data := body.Structured
	if body.ResultRef != nil {
		content, err := api.host.Endpoint().ReadContent(ctx, body.ResultRef.Ref)
		if err != nil {
			t.Fatal(err)
		}
		data = content.Data
	}
	var result builtin.ScriptResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRunScriptPreservesExactNumbersFromAnInstalledTool(t *testing.T) {
	r := openCallingRuntime(t, approval.ModeYolo)
	activateWorkflow(r.poMCPRuntime, filepath.Join(firstPartyPackages, "code-mode"), "script-engine", codemode.Reference, "code-mode")
	const exact = `{"amounts":[0.10,0.10000000000000001,25e-1,1e-400],"ids":[9007199254740992,9007199254740993]}`
	r.installTool(testsupport.Must(pluginsdk.NewQueryTool(fixtureTool, func(_ context.Context, input valueInput) (toolcontract.Output, error) {
		if input.Value == "missing" {
			return toolcontract.NewJSONOutput([]byte("null"))
		}
		return toolcontract.NewJSONOutput([]byte(exact))
	})), nil)
	name := r.calls[0].Name
	r.calls[0] = chat.ToolCall{Name: string(builtin.RunScript), Arguments: generatedJSON(t, builtin.ScriptArguments{
		Summary: "Read IDs and amounts",
		Tools:   []string{name},
		Script: fmt.Sprintf(`
const row = await tools[%[1]q]({value: "events"});
if (await tools[%[1]q]({value: "missing"}) !== null) throw new Error("expected null");
return [row.ids, row.amounts];`, name),
	}).String()}
	run := r.start()
	run.end()
	result := recordedScriptResult(t, t.Context(), r.api, run.id)
	const want = `[[9007199254740992,"9007199254740993"],[0.1,"0.10000000000000001",2.5,"1e-400"]]`
	if result.Status != builtin.ScriptCompleted || result.Output != want {
		t.Fatalf("script result = %+v, want %s", result, want)
	}
	if len(result.Calls) != 2 || string(result.Calls[0].Result) != exact || string(result.Calls[1].Result) != "null" {
		t.Fatalf("recorded results lost the original values: %s", generatedJSON(t, result.Calls))
	}
}

// An installed package's read-only Tools reach a script through the installed
// process after the user approves the script once; its writes cannot be declared.
func TestRunScriptCallsInstalledReadsAfterOneApproval(t *testing.T) {
	var declared atomic.Value
	declared.Store([2]string{})
	var observed sync.Map
	scriptCall := func(id, summary, source, name string) (*chat.Response, error) {
		arguments, err := json.Marshal(map[string]any{"summary": summary, "script": source, "tools": []string{name}})
		if err != nil {
			return nil, err
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{ID: id, Name: string(builtin.RunScript), Arguments: string(arguments)}))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	}
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("title"), nil
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil {
					text, _ := part.ToolResult.Output.Text()
					observed.Store(part.ToolResult.ID, fmt.Sprintf("%t %s", part.ToolResult.IsError, text))
				}
			}
		}
		names := declared.Load().([2]string)
		if _, done := observed.Load("read"); done {
			return completedTextResponse("done"), nil
		}
		if _, done := observed.Load("write"); done {
			name, err := json.Marshal(names[0])
			if err != nil {
				return nil, err
			}
			return scriptCall("read", "Inspect issue", fmt.Sprintf(`
let issue;
try { await tools[%[1]s]({ repository: "../private", number: 42 }); } catch (error) { issue = error.status + ": " + error.message; }
return { declared: Object.keys(tools), issue, required: describeTool(%[1]s).inputSchema.required };`, name), names[0])
		}
		return scriptCall("write", "Open issue", "return 1;", names[1])
	})
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeBalanced
	cfg.modelProviders = scriptedProviders{model: model}
	r := poMCPOpen(t, cfg)
	activateWorkflow(r, filepath.Join(firstPartyPackages, "code-mode"), "script-engine", codemode.Reference, "code-mode")
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "github"))
	getIssue, createIssue := r.awaitTool(installed.ID, "github_get_issue").Name, r.awaitTool(installed.ID, "github_create_issue").Name
	declared.Store([2]string{getIssue, createIssue})

	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "installed script"}}, fixtureCommandKey("script-session")).(*protocol.SessionInfo)
	runID := r.runText(session.ID, "inspect", fixtureCommandKey("script-run"))
	prompt := r.pendingRequest(runID, protocol.RequestApproval)
	if prompt.Options.Proposal == nil || prompt.Options.Proposal.Tool.Name != string(builtin.RunScript) ||
		!slices.Contains(prompt.Options.Proposal.Risk.Reasons, "scriptTools") || prompt.Options.Proposal.Risk.Level != protocol.RiskHigh {
		t.Fatalf("approval prompt = %+v", prompt.Options.Proposal)
	}
	if fields := prompt.Options.EditableFields; !slices.Equal(fields, []string{"script", "summary"}) {
		t.Fatalf("editable script fields = %v", fields)
	}
	changed := map[string]any{"summary": "Inspect issue", "script": "return 1;", "tools": []string{"read"}}
	r.mustFail(delivery.RequestsPreview, previewApprovalRequest(t, prompt, protocol.DecisionAllow, changed, false), "", protocol.ErrEditForbidden)
	r.respond(decision(prompt, protocol.DecisionAllow), fixtureCommandKey("script-approve"))

	write, _ := observed.Load("write")
	if want := fmt.Sprintf("true invalid effective arguments: tool: invalid arguments: %q is not a read-only tool a script can call", createIssue); write != want {
		t.Fatalf("write script = %q, want %q", write, want)
	}
	read, _ := observed.Load("read")
	want := fmt.Sprintf(`false {"declared":[%q],"issue":"rejected: github: repository or file path is invalid","required":["repository","number"]}`, getIssue) + "\n\nTool calls: 1 rejected."
	if read != want {
		t.Fatalf("read script = %q, want %q", read, want)
	}
}

func TestRunScriptCancelsTheOriginalCallbackAndWithdrawsOnDisable(t *testing.T) {
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if !slices.ContainsFunc(request.Tools, func(tool toolcontract.Definition) bool { return tool.Name == string(builtin.RunScript) }) {
			return completedTextResponse("Script engine unavailable"), nil
		}
		message := chat.NewAssistantMessage(chat.NewToolCallPart(chat.ToolCall{
			ID: "held-script", Name: string(builtin.RunScript),
			Arguments: `{"summary":"Read one file","script":"return await tools.read({ path: 'file.txt' });","tools":["read"]}`,
		}))
		return chat.NewResponse(&message, chat.FinishReasonToolCalls, nil)
	})
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{model: model}
	workspace := cfg.defaultWorkspacePath
	pipePath := filepath.Join(workspace, "hold-read")
	if err := unix.Mkfifo(pipePath, 0o600); err != nil {
		t.Fatal(err)
	}
	pipe, err := os.OpenFile(pipePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pipe.Close() })
	writeHookSource(t, cfg.userHome, `{"hooks":[{"event":"PreToolUse","matcher":"read","command":"printf started > read-started; IFS= read -r release < hold-read"}]}`)
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watcher.Close() })
	if err := watcher.Add(workspace); err != nil {
		t.Fatal(err)
	}
	r := poMCPOpen(t, cfg)
	engine := activateWorkflow(r, filepath.Join(firstPartyPackages, "code-mode"), "script-cancel-engine", codemode.Reference, "code-mode")
	activateHookProvider(t, r.api)
	ctx := t.Context()
	session, err := r.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, workspace), Title: "Cancel script"}})
	if err != nil {
		t.Fatal(err)
	}
	begin := func() (*protocol.Started, *sessionObservation) {
		t.Helper()
		started, events, err := r.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Read the file."}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return started, events
	}
	started, events := begin()
	heldRunHook{ctx: ctx, watcher: watcher}.waitForHookFile(t, filepath.Join(workspace, "read-started"))
	canceled, err := r.api.command[*protocol.Cancellation](ctx, "runs.cancel", cancelRequest(t, r.api, started.RunID, "Cancel the original read"))
	if err != nil || canceled.Outcome == nil || canceled.Outcome.Kind != runoutcome.Canceled {
		current, _ := r.api.query[*protocol.RunDetail](ctx, "runs.get", protocol.GetRunRequest{SessionKey: session.Key(), RunID: started.RunID})
		items, _ := r.api.query[*protocol.ItemPage](ctx, "items.list", protocol.ListItemsRequest{SessionKey: started.SessionKey, RunID: started.RunID, Order: protocol.ItemOrderAsc})
		t.Fatalf("cancel script = %+v, %v; Run = %s; items = %s", canceled, err, generatedJSON(t, current), generatedJSON(t, items))
	}
	awaitBoundary(t, events, "script callback cancellation")
	result := recordedScriptResult(t, ctx, r.api, started.RunID)
	if result.Status != builtin.ScriptCanceled ||
		len(result.Calls) != 1 || result.Calls[0].Tool != string(builtin.Read) || result.Calls[0].Status != builtin.ScriptCallUnconfirmed {
		t.Fatalf("canceled script evidence = %+v", result)
	}
	r.must(delivery.PluginsSetEnablement, r.enablement(engine.ID, false), "disable-canceled-engine")
	next, stream := begin()
	awaitBoundary(t, stream, "ordinary Run after disabling Code Mode")
	finished, err := r.api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, r.api, next.RunID))
	if err != nil || finished.Run.Outcome == nil || finished.Run.Outcome.Kind != runoutcome.Completed {
		t.Fatalf("Run without Code Mode = %+v, %v", finished, err)
	}
}

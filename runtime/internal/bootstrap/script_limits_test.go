package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/plugin/codemode"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

func TestRunScriptRecordsEngineBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		script string
		status builtin.ScriptStatus
		output string
		calls  int
	}{
		{
			name:   "only_declared_tools_are_available",
			script: `return [Object.keys(tools), ["process", "require", "fetch", "setTimeout"].filter(name => typeof globalThis[name] !== "undefined")];`,
			status: builtin.ScriptCompleted,
			output: `[["read"],[]]`,
		},
		{
			name:   "logs_and_return_preserve_blank_lines",
			script: `console.log(""); console.log("\nfirst"); return "last\n";`,
			status: builtin.ScriptCompleted,
			output: "\n\nfirst\nlast\n",
		},
		{
			name: "a_settled_script_cannot_log_or_call_again",
			script: fmt.Sprintf(`
Promise.resolve().then(() => {}).then(() => {
  console.log("too late");
  return tools.read({path: "late.txt"});
});
return "x".repeat(%d);`, codemode.OutputBytes),
			status: builtin.ScriptCompleted,
			output: strings.Repeat("x", codemode.OutputBytes),
		},
		{
			name:   "output_written_before_the_limit_survives",
			script: fmt.Sprintf(`console.log("first page"); return "x".repeat(%d);`, codemode.OutputBytes),
			status: builtin.ScriptOutputLimitExceeded,
			output: "first page",
		},
		{
			name:   "a_batch_stops_at_the_first_excess_call",
			script: fmt.Sprintf(`return await Promise.all(Array.from({length: %d}, (_, i) => tools.read({path: "page-" + i + ".txt"})));`, codemode.Calls+2),
			status: builtin.ScriptCallLimitExceeded,
			calls:  codemode.Calls + 1,
		},
		{
			name:   "a_promise_with_no_possible_completion_fails",
			script: `await new Promise(() => {});`,
			status: builtin.ScriptFailed,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := generatedJSON(t, builtin.ScriptArguments{
				Summary: "Inspect script boundaries", Script: test.script, Tools: []string{string(builtin.Read)},
			})
			model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) == 0 || toolResultNamed(request, string(builtin.RunScript)) != nil {
					return completedTextResponse("done"), nil
				}
				return toolCallResponse(chat.ToolCall{ID: "script", Name: string(builtin.RunScript), Arguments: args.String()}), nil
			})
			_, runtime, ctx, _ := newSessionStateE2ERuntime(t, model)
			activateWorkflow(runtime, filepath.Join(firstPartyPackages, "code-mode"), "script-engine", codemode.Reference, "code-mode")
			session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: test.name}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
			started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Run the script."}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			awaitBoundary(t, events, test.name)
			result := recordedScriptResult(t, ctx, runtime.api, started.RunID)
			if result.Status != test.status || result.Output != test.output || len(result.Calls) != test.calls {
				t.Fatalf("script status=%q output=%.100q calls=%d error=%q", result.Status, result.Output, len(result.Calls), result.Error)
			}
			if test.status == builtin.ScriptCallLimitExceeded {
				last := result.Calls[codemode.Calls]
				if last.Status != builtin.ScriptCallNotDispatched || last.Tool != string(builtin.Read) ||
					string(last.Arguments["path"]) != fmt.Sprintf(`"page-%d.txt"`, codemode.Calls) {
					t.Fatalf("first call over the limit = %+v", last)
				}
			}
		})
	}
}

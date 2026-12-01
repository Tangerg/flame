package bootstrap

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/packages/go-sdk/builtin"
	"github.com/Tangerg/flame/packages/go-sdk/plugin/codemode"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/flame/runtime/internal/delivery"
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
			name:   "only declared tools are available",
			script: `return [Object.keys(tools), ["process", "require", "fetch", "setTimeout"].filter(name => typeof globalThis[name] !== "undefined")];`,
			status: builtin.ScriptCompleted,
			output: `[["read"],[]]`,
		},
		{
			name:   "output written before the limit survives",
			script: fmt.Sprintf(`console.log("first page"); return "x".repeat(%d);`, codemode.OutputBytes),
			status: builtin.ScriptOutputLimitExceeded,
			output: "first page",
		},
		{
			name:   "a batch stops at the first excess call",
			script: fmt.Sprintf(`return await Promise.all(Array.from({length: %d}, () => tools.read({path: "page.txt"})));`, codemode.Calls+2),
			status: builtin.ScriptCallLimitExceeded,
			calls:  codemode.Calls + 1,
		},
		{
			name:   "a promise with no possible completion fails",
			script: `await new Promise(() => {});`,
			status: builtin.ScriptFailed,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := generatedJSON(t, builtin.ScriptArguments{
				Summary: "Inspect script boundaries", Script: test.script, Tools: []string{string(builtin.Read)},
			})
			model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
				if len(request.Tools) == 0 || toolResultNamed(request, string(builtin.RunScript)) != nil {
					return completedTextResponse("done"), nil
				}
				return toolCallResponse(chat.ToolCall{ID: "script", Name: string(builtin.RunScript), Arguments: args.String()}), nil
			})}
			_, runtime, ctx, _ := newSessionStateE2ERuntime(t, model)
			activateWorkflow(runtime, filepath.Join(firstPartyPackages, "code-mode"), "script-engine", codemode.Reference, "code-mode")
			session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{Title: test.name}, "session").(*protocol.Session)
			started, events, err := runtime.api.StartRun(ctx, protocol.StartRunRequest{
				SessionID: session.ID, Input: []protocol.ContentBlock{{Type: protocol.ContentBlockText, Text: "Run the script."}},
			})
			if err != nil {
				t.Fatal(err)
			}
			waitForRunEvents(t, collectRunEvents(events), test.name)
			result := recordedScriptResult(t, ctx, runtime.api, started.RunID)
			if result.Status != test.status || result.Output != test.output || len(result.Calls) != test.calls {
				t.Fatalf("script status=%q output=%.100q calls=%d error=%q", result.Status, result.Output, len(result.Calls), result.Error)
			}
			if test.status == builtin.ScriptCallLimitExceeded && result.Calls[codemode.Calls].Status != builtin.ScriptCallNotDispatched {
				t.Fatalf("first call over the limit = %+v", result.Calls[codemode.Calls])
			}
		})
	}
}

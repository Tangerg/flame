package bootstrap

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/tool"
)

// Every delegation adds to the path that names its caller, so the deepest Run
// is the first whose calls outgrow a limit on that name.
func TestDeepestSubagentRunsItsTools(t *testing.T) {
	const note = "written where the deepest subagent looks"
	var depth int
	var reply string
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("deep read"), nil
		}
		if results := clonedToolResults(request.Messages); len(results) != 0 {
			reply, _ = results[0].Output.Text()
			return completedTextResponse(reply), nil
		}
		if slices.ContainsFunc(request.Tools, func(offered tool.Definition) bool {
			return offered.Name == string(builtin.DelegateTask)
		}) {
			depth++
			return toolCallResponse(chat.ToolCall{ID: "deeper", Name: string(builtin.DelegateTask), Arguments: `{"summary":"Go deeper","instructions":"Read the note."}`}), nil
		}
		return toolCallResponse(chat.ToolCall{ID: "note", Name: "read", Arguments: `{"path":"note.txt"}`}), nil
	})}
	_, r, _, home := newSessionStateE2ERuntime(t, model)
	if err := os.WriteFile(filepath.Join(home, "note.txt"), []byte(note), 0600); err != nil {
		t.Fatal(err)
	}
	activateHookProvider(t, r.api)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, home), Title: "deep delegation"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	r.runText(session.ID, "delegate as deep as you can", fixtureCommandKey("delegate"))
	if depth < 2 || !strings.Contains(reply, note) {
		t.Fatalf("a call %d delegations down did not reach its Tool: %q", depth, reply)
	}
}

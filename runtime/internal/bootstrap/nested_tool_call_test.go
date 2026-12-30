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
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Every delegation adds to the path that names its caller, so the deepest Run
// is the first whose calls outgrow a limit on that name.
func TestDeepestSubagentRunsItsTools(t *testing.T) {
	const note = "written where the deepest subagent looks"
	var depth int
	var reply string
	model := chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("deep read"), nil
		}
		if results := clonedToolResults(request.Messages); len(results) != 0 {
			result := results[len(results)-1]
			if result.ID == "past-limit" && result.IsError {
				return toolCallResponse(chat.ToolCall{ID: "note", Name: "read", Arguments: `{"path":"note.txt"}`}), nil
			}
			reply, _ = result.Output.Text()
			return completedTextResponse(reply), nil
		}
		id := "past-limit"
		if slices.ContainsFunc(request.Tools, func(offered toolcontract.Definition) bool {
			return offered.Name == string(builtin.DelegateTask)
		}) {
			depth++
			id = "deeper"
		}
		return toolCallResponse(chat.ToolCall{ID: id, Name: string(builtin.DelegateTask), Arguments: `{"summary":"Go deeper","instructions":"Read the note."}`}), nil
	})
	_, r, _, home := newSessionStateE2ERuntime(t, model)
	if err := os.WriteFile(filepath.Join(home, "note.txt"), []byte(note), 0o600); err != nil {
		t.Fatal(err)
	}
	activateHookProvider(t, r.api)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, home), Title: "deep delegation"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	root := r.runText(session.ID, "delegate as deep as you can", fixtureCommandKey("delegate"))
	if depth < 2 || !strings.Contains(reply, note) {
		t.Fatalf("a call %d delegations down did not reach its Tool: %q", depth, reply)
	}
	items := r.must(delivery.ItemsList, protocol.ListItemsRequest{
		SessionKey: session.Key(), RunID: root, Order: protocol.ItemOrderAsc, IncludeChildren: new(true),
	}, "").(*protocol.ItemPage)
	var refused int
	for _, item := range items.Data {
		if item.Kind != protocol.ItemTool || item.State != protocol.ItemFailed {
			continue
		}
		refused++
		if item.Body.Type != protocol.BodyRestricted || item.Body.Tool != nil || len(item.Body.Arguments) != 0 {
			t.Fatalf("the deepest Run attributed an unavailable delegate: %+v", item.Body)
		}
	}
	if refused != 1 {
		t.Fatalf("got %d rejected tools, want one unavailable delegate", refused)
	}
}

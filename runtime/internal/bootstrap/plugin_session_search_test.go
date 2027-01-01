package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/run/approval"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/scope/core/chat"
)

// What was said in a Session is found by a person and by the agent for as long
// as that Session holds it, whether or not the plugin ran when it was said.
func TestEarlierSessionsAreFoundByWhatWasSaid(t *testing.T) {
	type turn struct {
		answer string
		call   *chat.ToolCall
	}
	var next atomic.Value
	var output atomic.Value
	cfg := testRuntimeConfig(t)
	cfg.approvalMode = approval.ModeYolo
	cfg.modelProviders = scriptedProviders{model: chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		turn := next.Load().(turn)
		if turn.call == nil {
			return completedTextResponse(turn.answer), nil
		}
		if result := toolResultNamed(request, turn.call.Name); result != nil {
			text, _ := result.Output.Text()
			output.Store(text)
			return completedTextResponse("Done."), nil
		}
		return toolCallResponse(deferredToolCall(request, "discover", *turn.call)), nil
	})}
	r := poMCPOpen(t, cfg)
	installed := poMCPActivate(r, filepath.Join(firstPartyPackages, "session-search"))
	r.awaitTool(installed.ID, "sessions_search")

	say := func(session *protocol.SessionInfo, question, answer string) string {
		t.Helper()
		next.Store(turn{answer: answer})
		return r.runText(session.ID, question, fixtureCommandKey(question))
	}
	open := func(title, folder string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			Title: title, WorkspaceID: testWorkspaceID(t, r.api, folder),
		}}, fixtureCommandKey("open "+title)).(*protocol.SessionInfo)
	}
	// The plugin reads a Session after Runtime has committed it.
	found := func(words string, want ...string) {
		t.Helper()
		request := installedCapabilityRequests(t, installed, "session-search")(testsupport.SessionSearchFindV1Method, testsupport.SessionSearchFindV1Input{Query: &words})
		deadline := time.After(10 * time.Second)
		for {
			var titles []string
			result := pluginOutput[testsupport.SessionSearchFindV1Output](r, request, "")
			for _, match := range result.Matches {
				titles = append(titles, match.Title)
			}
			if slices.Equal(titles, want) && result.Incomplete == nil {
				return
			}
			select {
			case <-deadline:
				t.Fatalf("%q finds %q, want %q", words, titles, want)
			case <-time.After(25 * time.Millisecond):
			}
		}
	}

	release := open("Release", cfg.defaultWorkspacePath)
	kept := say(release, "发布窗口定在什么时候？", "We release on Thursdays, after the Café review.")
	elsewhere := open("Elsewhere", t.TempDir())
	say(elsewhere, "When is the room free?", "Thursday is taken.")
	found("窗口", "Release")
	found("cafe thurs", "Release")
	found("thursday", "Elsewhere", "Release")
	found("thursday window")

	ask := func(tool string, arguments map[string]any) string {
		t.Helper()
		next.Store(turn{call: &chat.ToolCall{ID: "ask", Name: tool, Arguments: generatedJSON(t, arguments).String()}})
		asking := open(tool+generatedJSON(t, arguments).String(), cfg.defaultWorkspacePath)
		r.runText(asking.ID, "What did we agree?", fixtureCommandKey("ask "+asking.ID))
		return output.Load().(string)
	}
	type matches struct {
		Matches []struct {
			SessionID string `json:"session_id"`
			MessageID string `json:"message_id"`
		} `json:"matches"`
	}
	search := func(arguments map[string]any) (sessions []string, result matches) {
		t.Helper()
		text := ask("sessions_search", arguments)
		if err := json.Unmarshal([]byte(text), &result); err != nil {
			t.Fatalf("search result %q: %v", text, err)
		}
		for _, match := range result.Matches {
			sessions = append(sessions, match.SessionID)
		}
		return sessions, result
	}
	sessions, here := search(map[string]any{"query": "thursday"})
	if !slices.Equal(sessions, []string{release.ID}) {
		t.Fatalf("the agent found %q in its project, want only %q", sessions, release.ID)
	}
	if sessions, _ = search(map[string]any{"query": "thursday", "all_projects": true}); !slices.Equal(sessions, []string{elsewhere.ID, release.ID}) {
		t.Fatalf("the agent found %q in all projects", sessions)
	}
	var read struct {
		Messages []struct {
			Text string `json:"text"`
		} `json:"messages"`
	}
	text := ask("sessions_read", map[string]any{"session_id": release.ID, "message_id": here.Matches[0].MessageID})
	if err := json.Unmarshal([]byte(text), &read); err != nil || len(read.Messages) != 2 ||
		read.Messages[0].Text != "发布窗口定在什么时候？" || read.Messages[1].Text != "We release on Thursdays, after the Café review." {
		t.Fatalf("the agent read %q: %v", text, err)
	}

	r.switchPlugin(installed, false, "stop searching")
	say(release, "And the notes?", "Publish them on Thursday too.")
	say(open("Notes", cfg.defaultWorkspacePath), "Who writes them?", "Ana, every Thursday.")
	r = reopenPluginRuntime(t, r, &cfg)
	r.switchPlugin(installed, true, "search again")
	r.awaitTool(installed.ID, "sessions_search")
	found("thursday", "Notes", "Release", "Elsewhere")
	found("publish thursday", "Release")

	rollback := reviewRollback(t, r.Endpoint(), release.ID, kept, protocol.RollbackHistory)
	if _, err := callSessionRollback(t.Context(), r.Endpoint(), rollback, fixtureCommandKey("drop the notes")); err != nil {
		t.Fatal(err)
	}
	found("publish thursday")
	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, elsewhere.ID), fixtureCommandKey("delete elsewhere"))
	found("thursday", "Notes", "Release")
}

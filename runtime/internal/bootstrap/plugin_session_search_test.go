package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"path/filepath"
	"slices"
	"strings"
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
			Count     int    `json:"matching_messages"`
			Excerpt   string `json:"excerpt"`
		} `json:"matches"`
		NextCursor string `json:"next_cursor"`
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
	type window struct {
		Messages []struct {
			ID        string `json:"message_id"`
			Text      string `json:"text"`
			Truncated bool   `json:"truncated"`
		} `json:"messages"`
		Earlier string `json:"earlier_message_id"`
		Later   string `json:"later_message_id"`
	}
	around := func(sessionID, messageID string) window {
		t.Helper()
		input := map[string]any{"session_id": sessionID}
		if messageID != "" {
			input["message_id"] = messageID
		}
		var page window
		if err := json.Unmarshal([]byte(ask("sessions_read", input)), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	read := around(release.ID, here.Matches[0].MessageID)
	if len(read.Messages) != 2 || read.Messages[0].Text != "发布窗口定在什么时候？" || read.Messages[1].Text != "We release on Thursdays, after the Café review." {
		t.Fatalf("the agent read %+v", read)
	}

	r.switchPlugin(installed, false, "stop searching")
	say(release, "And the notes?", "Publish them on Thursday too.")
	notes := open("Notes", cfg.defaultWorkspacePath)
	say(notes, "Who writes them?", "Ana, every Thursday.")
	r = reopenPluginRuntime(t, r, &cfg)
	r.switchPlugin(installed, true, "search again")
	r.awaitTool(installed.ID, "sessions_search")
	found("thursday", "Notes", "Release", "Elsewhere")
	found("publish thursday", "Release")

	first, page := search(map[string]any{"query": "thursday", "all_projects": true, "limit": 2})
	if !slices.Equal(first, []string{notes.ID, release.ID}) || page.Matches[1].Count != 2 || page.NextCursor == "" {
		t.Fatalf("newest matches: %+v", page)
	}
	older, rest := search(map[string]any{"query": "thursday", "all_projects": true, "limit": 2, "cursor": page.NextCursor})
	if !slices.Equal(older, []string{elsewhere.ID}) || rest.NextCursor != "" {
		t.Fatalf("older matches: %+v, want only %s", rest, elsewhere.ID)
	}

	_, newest := search(map[string]any{"query": "thursday", "session_id": release.ID, "limit": 1})
	if len(newest.Matches) != 1 || newest.Matches[0].Count != 2 || newest.NextCursor == "" {
		t.Fatalf("newest matching message: %+v", newest)
	}
	_, earlier := search(map[string]any{"query": "thursday", "session_id": release.ID, "limit": 1, "cursor": newest.NextCursor})
	if len(earlier.Matches) != 1 || earlier.Matches[0].MessageID != here.Matches[0].MessageID || earlier.Matches[0].Count != 2 || earlier.NextCursor != "" {
		t.Fatalf("earlier matching message: %+v", earlier)
	}

	guide := open("Handbook", cfg.defaultWorkspacePath)
	const answer = "Open the [field**guide**](https://example.invalid/hiddendestination)."
	say(guide, "Where are the instructions?", answer)
	found("instructions", "Handbook")
	if hidden, _ := search(map[string]any{"query": "hiddendestination"}); len(hidden) != 0 {
		t.Errorf("a hidden link destination matched %v", hidden)
	}
	visible, match := search(map[string]any{"query": "fieldguide"})
	if !slices.Equal(visible, []string{guide.ID}) || match.Matches[0].Excerpt != "Open the fieldguide." {
		t.Fatalf("visible label: %+v", match)
	}
	if full := around(guide.ID, match.Matches[0].MessageID); len(full.Messages) != 2 || full.Messages[1].Text != answer {
		t.Fatalf("the original message changed: %+v", full)
	}

	long := open("Long", cfg.defaultWorkspacePath)
	const question = "Which messages surround the paginationmarker?"
	say(long, question, strings.Repeat("details ", 3001))
	found("paginationmarker", "Long")
	last := around(long.ID, "")
	if len(last.Messages) != 1 || !last.Messages[0].Truncated || last.Earlier == "" || last.Later != "" {
		t.Fatal("the long answer should fill the page and point to the preceding question")
	}
	previous := around(long.ID, last.Earlier)
	if len(previous.Messages) != 1 || previous.Messages[0].ID != last.Earlier || previous.Messages[0].Text != question || previous.Later != last.Messages[0].ID || previous.Earlier != "" {
		t.Fatal("the preceding question should point back to the long answer")
	}

	rollback := reviewRollback(t, r.Endpoint(), release.ID, kept, protocol.RollbackHistory)
	if _, err := callSessionRollback(t.Context(), r.Endpoint(), rollback, fixtureCommandKey("drop the notes")); err != nil {
		t.Fatal(err)
	}
	found("publish thursday")
	r.must(delivery.SessionsDelete, deletionRequest(t, r.api, elsewhere.ID), fixtureCommandKey("delete elsewhere"))
	found("thursday", "Notes", "Release")
}

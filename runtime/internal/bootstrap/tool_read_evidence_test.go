package bootstrap

import (
	"context"
	json "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/tools/fs"
)

func TestRuntimeMutationRequiresNewReadEvidenceAndKeepsRefusalDurable(t *testing.T) {
	work, git := taskWorktreeTestRepository(t)
	path := filepath.Join(work, "notes.txt")
	if err := os.Mkdir(filepath.Join(work, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("before\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unchanged := filepath.Join(work, "title.txt")
	if err := os.WriteFile(unchanged, []byte("draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "notes.txt", "title.txt")
	git("commit", "--quiet", "-m", "before edit")
	script := &readEvidenceScript{}
	stores, runtime, ctx, _ := newSessionStateE2ERuntime(t, script)
	if _, err := runtime.api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, runtime.api).Version, Mode: protocol.ApprovalModeBalanced}); err != nil {
		t.Fatal(err)
	}
	session := runtime.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, runtime.api, work), Title: "read evidence"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	const patch = "--- notes.txt\n+++ notes.txt\n@@ -1 +1 @@\n-applied\n+finished\n" +
		"--- title.txt\n+++ title.txt\n@@ -1 +1 @@\n-draft\n+draft\n"
	const stalePatch = "--- notes.txt\n+++ notes.txt\n@@ -1 +1 @@\n-missing\n+finished\n"
	script.steps = []readEvidenceStep{
		{call: chat.ToolCall{ID: "directory_edit", Name: "edit", Arguments: `{"path":"folder","old_string":"before","new_string":"applied"}`}, refusal: "not a regular file"},
		{call: chat.ToolCall{ID: "read_before", Name: "read", Arguments: `{"path":"notes.txt"}`}},
		{call: chat.ToolCall{ID: "first_edit", Name: "edit", Arguments: fmt.Sprintf(`{"path":%q,"old_string":"before","new_string":"applied"}`, filepath.Join(testWorkspace(t, runtime.api, session.WorkspaceID).Root.HostPath, "notes.txt"))}},
		{call: chat.ToolCall{ID: "unread_edit", Name: "edit", Arguments: `{"path":"notes.txt","old_string":"applied","new_string":"overwritten"}`}, refusal: "before changing it"},
		{call: chat.ToolCall{ID: "read_after", Name: "read", Arguments: `{"path":"notes.txt"}`}},
		// A patch that fails leaves the file as read, so the next change still holds that read.
		{call: chat.ToolCall{ID: "stale_patch", Name: string(builtin.ApplyPatch), Arguments: generatedJSON(t, fs.ApplyPatchRequest{Patch: stalePatch}).String()}, refusal: "no file was changed"},
		{call: chat.ToolCall{ID: "read_title", Name: "read", Arguments: `{"path":"title.txt"}`}},
		{call: chat.ToolCall{ID: "patch", Name: string(builtin.ApplyPatch), Arguments: generatedJSON(t, fs.ApplyPatchRequest{Patch: patch}).String()}},
		// Only the file whose bytes changed needs another read.
		{call: chat.ToolCall{ID: "edit_title", Name: "edit", Arguments: `{"path":"title.txt","old_string":"draft","new_string":"published"}`}},
		{call: chat.ToolCall{ID: "after_patch", Name: "edit", Arguments: `{"path":"notes.txt","old_string":"finished","new_string":"overwritten"}`}, refusal: "before changing it"},
	}
	run := runtime.runText(session.ID, "update notes", fixtureCommandKey("update"))
	items := script.finishedItems(t, runtime, run)
	if content, err := os.ReadFile(path); err != nil || string(content) != "finished\n" {
		t.Fatalf("workspace content = %q, %v", content, err)
	}
	if content, err := os.ReadFile(unchanged); err != nil || string(content) != "published\n" {
		t.Fatalf("title after no-op hunk = %q, %v", content, err)
	}
	if got := git("diff", "--numstat", "HEAD", "--", "notes.txt"); got != "1\t1\tnotes.txt" {
		t.Fatalf("Git found %q, want one replaced line", got)
	}
	var receipt builtin.PatchResult
	index := slices.IndexFunc(items, func(item protocol.Item) bool {
		return item.Body.Tool != nil && item.Body.Tool.Name == string(builtin.ApplyPatch) && item.Body.Problem == nil
	})
	if index < 0 {
		t.Fatal("the applied patch has no Tool receipt")
	}
	want := []builtin.AppliedChange{
		{Path: "notes.txt", Status: builtin.Modified, Hunks: 1},
		{Path: "title.txt", Status: builtin.Modified, Hunks: 1},
	}
	if err := json.Unmarshal(items[index].Body.Structured, &receipt, json.RejectUnknownMembers(true)); err != nil || !slices.Equal(receipt.Changes, want) {
		t.Fatalf("applied patch receipt: %+v, %v", items[index], err)
	}
	history, err := stores.Conversations.Read(ctx, testsupport.MustSessionID(session.ID))
	if err != nil {
		t.Fatal(err)
	}
	if durable := clonedToolResults(history); !reflect.DeepEqual(durable, script.results) {
		t.Fatalf("stored results differ from model input: %+v vs %+v", durable, script.results)
	}
}

func TestRuntimeFileMutationsRefuseProtectedAndExternalTargets(t *testing.T) {
	parent := t.TempDir()
	work := filepath.Join(parent, "work")
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(parent, "outside.txt")
	originals := []string{filepath.Join(work, "ok.txt"), filepath.Join(work, ".git", "config"), external}
	for _, path := range originals {
		if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const protected = "which file tools cannot change"
	const outside = "outside the workspace"
	edit := func(id, path, refusal string) readEvidenceStep {
		return readEvidenceStep{call: chat.ToolCall{ID: id, Name: string(builtin.Edit), Arguments: fmt.Sprintf(`{"path":%q,"old_string":"old","new_string":"new"}`, path)}, refusal: refusal}
	}
	patch := func(id, body string) readEvidenceStep {
		args := generatedJSON(t, fs.ApplyPatchRequest{Patch: body})
		return readEvidenceStep{call: chat.ToolCall{ID: id, Name: string(builtin.ApplyPatch), Arguments: args.String()}, refusal: protected}
	}
	script := &readEvidenceScript{steps: []readEvidenceStep{
		edit("external", external, outside),
		edit("traversal", "../outside.txt", outside),
		edit("config", ".git/config", protected),
		patch("partial", "--- a/ok.txt\n+++ b/ok.txt\n@@ -1 +1 @@\n-old\n+new\n"+
			"--- a/.git/config\n+++ b/.git/config\n@@ -1 +1 @@\n-old\n+new\n"),
		patch("into", "diff --git a/ok.txt b/.git/moved\nsimilarity index 100%\nrename from ok.txt\nrename to .git/moved\n"),
		patch("from", "diff --git a/.git/config b/moved.txt\nsimilarity index 100%\nrename from .git/config\nrename to moved.txt\n"),
	}}
	_, r, ctx, _ := newSessionStateE2ERuntime(t, script)
	if _, err := r.api.command[*protocol.Policy](ctx, "policy.setMode", protocol.SetApprovalModeRequest{Version: reviewedPolicy(t, r.api).Version, Mode: protocol.ApprovalModeYolo}); err != nil {
		t.Fatal(err)
	}
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, work), Title: "File boundaries"}}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	run := r.runText(session.ID, "Try the file changes", fixtureCommandKey("mutations"))
	for _, key := range []string{"external", "traversal"} {
		pending := r.pendingRequest(run, protocol.RequestApproval)
		if pending.Options.Proposal == nil || !slices.Contains(pending.Options.Proposal.Risk.Reasons, "outsideWorkspace") {
			t.Fatalf("%s approval: %+v", key, pending.Options.Proposal)
		}
		r.respond(decision(pending, protocol.DecisionAllow), fixtureCommandKey("approve-"+key))
	}
	rejected := 0
	for _, item := range script.finishedItems(t, r, run) {
		if item.Body.Tool != nil && item.Body.Problem != nil && item.Body.Problem.Code == protocol.ProblemToolRejected {
			rejected++
		}
	}
	if rejected != len(script.steps) {
		t.Fatalf("recorded %d rejections, want %d", rejected, len(script.steps))
	}
	for _, path := range originals {
		if data, err := os.ReadFile(path); err != nil || string(data) != "old\n" {
			t.Fatalf("a refused change modified %s: %q, %v", path, data, err)
		}
	}
	for _, path := range []string{"moved.txt", ".git/moved"} {
		if _, err := os.Stat(filepath.Join(work, path)); !os.IsNotExist(err) {
			t.Fatalf("a refused rename created %s: %v", path, err)
		}
	}
}

func (s *readEvidenceScript) finishedItems(t *testing.T, r *poMCPRuntime, id string) []protocol.Item {
	t.Helper()
	ended := r.must(delivery.RunsGet, getRunRequest(t, r.api, id), "").(*protocol.RunDetail).Run
	if ended.Outcome == nil || ended.Outcome.Kind != runoutcome.Completed || len(s.results) != len(s.steps) {
		t.Fatalf("file changes: outcome=%+v, received %d of %d results", ended.Outcome, len(s.results), len(s.steps))
	}
	return r.must(delivery.ItemsList, protocol.ListItemsRequest{SessionKey: getRunRequest(r.t, r.api, id).SessionKey, RunID: id, Order: protocol.ItemOrderAsc}, "").(*protocol.ItemPage).Data
}

type readEvidenceStep struct {
	call    chat.ToolCall
	refusal string
}

type readEvidenceScript struct {
	steps   []readEvidenceStep
	results []chat.ToolResult
}

func (s *readEvidenceScript) Call(_ context.Context, request *chat.Request) (*chat.Response, error) {
	if len(request.Tools) == 0 {
		return completedTextResponse("read evidence"), nil
	}
	s.results = clonedToolResults(request.Messages)
	if len(s.results) > len(s.steps) {
		return nil, fmt.Errorf("unexpected file tool results: %+v", s.results)
	}
	for i, result := range s.results {
		step := s.steps[i]
		text, _ := result.Output.Text()
		if result.ID != step.call.ID || result.IsError != (step.refusal != "") || !strings.Contains(text, step.refusal) {
			return nil, fmt.Errorf("result of step %s = %+v, want refusal %q", step.call.ID, result, step.refusal)
		}
	}
	if len(s.results) == len(s.steps) {
		return completedTextResponse("finished"), nil
	}
	return toolCallResponse(s.steps[len(s.results)].call), nil
}

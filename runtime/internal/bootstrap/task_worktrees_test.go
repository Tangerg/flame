package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"
	"github.com/Tangerg/flame/sdk/go/sandbox"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/core/chatclient"
)

func taskWorktreeTestRepository(t *testing.T) (string, func(...string) string) {
	t.Helper()
	source := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{
			"-c", "user.name=Worktree Fixture", "-c", "user.email=fixture@example.test",
			"-c", "core.hooksPath=" + os.DevNull,
		}, args...)...)
		cmd.Dir = source
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, raw, err)
		}
		return strings.TrimSpace(string(raw))
	}
	git("init", "--quiet", "--template=", "--initial-branch=target")
	return source, git
}

func TestTaskWorktreeWritesRequireCallerIdentity(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "original checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	withoutKey := func(method delivery.Name, input any) {
		t.Helper()
		result := r.Endpoint().Invoke(t.Context(), method, input, protocol.CommandOptions{})
		if !errors.Is(result.Failure, protocol.ErrInvalidParams) {
			t.Errorf("%s without a key = %+v, %v; want invalid params", method, result.Value, result.Failure)
		}
	}
	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", "")
	registered := git("worktree", "list", "--porcelain")
	withoutKey(delivery.TaskWorktreesCreate, request)
	if after := git("worktree", "list", "--porcelain"); after != registered {
		t.Error("creation without a caller key registered a Git worktree")
	}

	handoff := r.must(delivery.TaskWorktreesCreate, request, "create-task-for-keyed-handoff").(*protocol.TaskTree)
	release := r.must(delivery.TaskWorktreesCreate, request, "create-task-for-keyed-release").(*protocol.TaskTree)
	const file = "draft.txt"
	if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, handoff.WorkspaceID).Root.HostPath, file), []byte("approved draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: handoff.ID, Version: handoff.Version}, "").(*protocol.Handoff)
	withoutKey(delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest})
	if status := git("status", "--porcelain"); status != "" {
		t.Errorf("handoff without a caller key changed the destination: %s", status)
	}
	withoutKey(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: release.ID, Version: release.Version})
	if _, err := os.Stat(testWorkspace(t, r.api, release.WorkspaceID).Root.HostPath); err != nil {
		t.Errorf("release without a caller key removed the checkout: %v", err)
	}
}

func TestTaskWorktreesKeepSeparateChangesAndHandoffAfterRestart(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	write := func(root, name string, body []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	requireContents := func(root, name string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s in %s = %q, %v", name, root, got, err)
		}
	}
	write(source, "shared.txt", []byte("base\n"))
	write(source, ".gitignore", []byte("setup.marker\n"))
	git("add", ".")
	git("commit", "--quiet", "-m", "initial snapshot")
	base := git("rev-parse", "HEAD")

	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	gitProgram, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	adapter := filepath.Join(t.TempDir(), "workspace-git")
	calls := filepath.Join(t.TempDir(), "git-calls")
	offline := filepath.Join(t.TempDir(), "upstream-unavailable")
	program := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> %q
for argument do
	if [ "$argument" = for-each-ref ] && [ -f %q ]; then exit 1; fi
done
exec %q "$@"
`, calls, offline, gitProgram)
	if err := os.WriteFile(adapter, []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	cfg.distribution.WorkspaceGit.Executable = adapter
	model := delegateRestartModel{chat.ModelFunc(func(_ context.Context, request *chat.Request) (*chat.Response, error) {
		if len(request.Tools) == 0 {
			return completedTextResponse("Worktree verification"), nil
		}
		for _, message := range request.Messages {
			for _, part := range message.Parts {
				if part.ToolResult != nil && part.ToolResult.ID == "verify-worktree" {
					return completedTextResponse("Verified the task workspace"), nil
				}
			}
		}
		return toolCallResponse(chat.ToolCall{ID: "verify-worktree", Name: "ask_user", Arguments: `{"questions":[{"question":"Continue the verification in this task workspace?"}]}`}), nil
	})}
	chatClient, err := chatclient.New(model)
	if err != nil {
		t.Fatal(err)
	}
	cfg.modelProviders = testChatResolver(chatClient)
	r := poMCPOpen(t, cfg)
	create := func(key, setup string) *protocol.TaskTree {
		t.Helper()
		return r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", setup), key).(*protocol.TaskTree)
	}
	var setup string
	if sandbox.Available() {
		setup = "printf ready > setup.marker"
	}
	a := create(fixtureCommandKey("worktree-create-a"), setup)
	b := create(fixtureCommandKey("worktree-create-b"), "")
	unused := create("worktree-create-unused", "")
	if !a.Available || !b.Available || a.BaseCommit != base || b.BaseCommit != base || a.WorkspaceID == b.WorkspaceID {
		t.Fatalf("task worktrees did not reserve separate directories at %s: %+v %+v", base, a, b)
	}
	if setup != "" {
		if a.Setup == nil || a.Setup.ExitCode == nil || *a.Setup.ExitCode != 0 {
			t.Fatalf("task setup did not finish in the managed workspace: %+v", a.Setup)
		}
		requireContents(testWorkspace(t, r.api, a.WorkspaceID).Root.HostPath, "setup.marker", []byte("ready"))
	}
	open := func(task *protocol.TaskTree, key string) *protocol.SessionInfo {
		t.Helper()
		return r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			Title: key, WorkspaceID: task.WorkspaceID,
		}}, key).(*protocol.SessionInfo)
	}
	first, second := open(a, fixtureCommandKey("worktree-session-a")), open(b, fixtureCommandKey("worktree-session-b"))
	write(testWorkspace(t, r.api, a.WorkspaceID).Root.HostPath, "shared.txt", []byte("first task\n"))
	write(testWorkspace(t, r.api, b.WorkspaceID).Root.HostPath, "shared.txt", []byte("second task\n"))
	binary := []byte{0, 15, 255, 89}
	write(testWorkspace(t, r.api, b.WorkspaceID).Root.HostPath, "attachment.bin", binary)
	requireContents(source, "shared.txt", []byte("base\n"))

	ctx := t.Context()
	firstRun, firstEvents, err := r.api.startObserved(ctx, first.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Verify the first task"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	secondRun, secondEvents, err := r.api.startObserved(ctx, second.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Verify the second task"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, firstEvents, "worktree verification")
	awaitBoundary(t, secondEvents, "worktree verification")
	question := func(runID string) protocol.Request {
		t.Helper()
		pending, err := r.api.query[*protocol.Page[protocol.Request]](ctx, "requests.list", protocol.ListRequestsRequest{RootRunID: runID})
		if err != nil || len(pending.Data) != 1 {
			t.Fatalf("original worktree verification did not keep its interruption: %+v, %v", pending, err)
		}
		return pending.Data[0]
	}
	questions := map[string]protocol.Request{firstRun.RunID: question(firstRun.RunID), secondRun.RunID: question(secondRun.RunID)}
	if firstRun.RunID == secondRun.RunID || questions[firstRun.RunID].ID == questions[secondRun.RunID].ID {
		t.Fatal("parallel worktrees reused an independent verification")
	}

	r = reopenPluginRuntime(t, r, &cfg)
	for _, want := range []*protocol.SessionInfo{first, second} {
		persisted, err := cfg.stores.Sessions.Get(ctx, testsupport.MustSessionID(want.ID))
		if err != nil || persisted.Workspace().Path() != testWorkspace(t, r.api, want.WorkspaceID).Root.HostPath {
			t.Fatalf("reopened SQLite session workspace = %q, %v; want %q", persisted.Workspace().Path(), err, testWorkspace(t, r.api, want.WorkspaceID).Root.HostPath)
		}
		found := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: want.ID}, "").(*protocol.SessionInfo)
		if found.WorkspaceID != want.WorkspaceID {
			t.Fatalf("restart changed the session workspace: %+v", found.WorkspaceID)
		}
	}
	for runID, original := range questions {
		if question(runID).ID != original.ID {
			t.Fatal("restart replaced the original verification permission")
		}
		watch := observeBefore(t, ctx, r.api, original.SessionID)
		watch.rootID = runID
		result := r.Endpoint().Invoke(ctx, delivery.RunsRespond, replyTo(original, "Continue"), protocol.CommandOptions{IdempotencyKey: "verify-" + runID})
		if result.Failure != nil {
			t.Fatal(result.Failure)
		}
		awaitBoundary(t, watch, "verification completion")
		verified := r.must(delivery.RunsGet, getRunRequest(t, r.api, runID), "").(*protocol.RunDetail).Run
		if verified.Outcome == nil || verified.Outcome.Kind != runoutcome.Completed {
			t.Fatalf("the original verification did not complete: %+v", verified)
		}
	}
	list := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(list.Data) != 3 {
		t.Fatalf("restart lost worktree custody: %+v", list.Data)
	}
	preview := func(task *protocol.TaskTree) *protocol.Handoff {
		t.Helper()
		return r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)
	}
	if patch := readTaskPatch(t, r, preview(a)); !strings.Contains(patch, "+first task") || strings.Contains(patch, "+second task") {
		t.Fatalf("the first task preview mixed worktrees: %q", patch)
	}
	chosen := preview(b)
	if chosen.Target.Branch != "target" || chosen.Target.Head != base || !strings.Contains(readTaskPatch(t, r, chosen), "+second task") || !strings.Contains(readTaskPatch(t, r, chosen), "attachment.bin") {
		t.Fatalf("the handoff preview lacks its exact destination and changes: %+v", chosen)
	}
	write(testWorkspace(t, r.api, b.WorkspaceID).Root.HostPath, "shared.txt", []byte("second task updated\n"))
	stale := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: chosen.Preview, Digest: chosen.Digest},
		protocol.CommandOptions{IdempotencyKey: "stale-worktree-handoff"})
	if !errors.Is(stale.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale worktree handoff was not fenced: %v", stale.Failure)
	}
	requireContents(source, "shared.txt", []byte("base\n"))
	chosen = preview(b)
	// Losing access to remote tracking metadata cannot invalidate an
	// already reviewed local handoff.
	if err := os.WriteFile(offline, nil, 0600); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: chosen.Preview, Digest: chosen.Digest}, "apply-worktree-handoff")
	r.must(delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: chosen.Preview, Digest: chosen.Digest}, "apply-worktree-handoff")
	if err := os.Remove(offline); err != nil {
		t.Fatal(err)
	}
	requireContents(source, "shared.txt", []byte("second task updated\n"))
	requireContents(source, "attachment.bin", binary)
	requireContents(testWorkspace(t, r.api, a.WorkspaceID).Root.HostPath, "shared.txt", []byte("first task\n"))
	requireContents(testWorkspace(t, r.api, b.WorkspaceID).Root.HostPath, "shared.txt", []byte("second task updated\n"))

	busy := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: a.ID, Version: a.Version},
		protocol.CommandOptions{IdempotencyKey: "release-worktree-in-use"})
	if !errors.Is(busy.Failure, protocol.ErrTaskInUse) {
		t.Fatalf("released a worktree with a bound session: %v", busy.Failure)
	}
	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: unused.ID, Version: unused.Version}, "release-unused-worktree")
	if _, err := os.Stat(testWorkspace(t, r.api, unused.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("released workspace still exists: %v", err)
	}
	requireContents(source, "shared.txt", []byte("second task updated\n"))
	routed, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"status --porcelain", "diff --no-ext-diff", "worktree add", "apply --index", "worktree remove"} {
		if !bytes.Contains(routed, []byte(operation)) {
			t.Errorf("operation %q did not reach the selected Git adapter", operation)
		}
	}
}

func TestTaskWorktreeReleasePreservesMovedRegistrationAndReplacements(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial snapshot")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)

	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", "")
	moved := r.must(delivery.TaskWorktreesCreate, request, fixtureCommandKey("move-task-worktree")).(*protocol.TaskTree)
	retained := r.must(delivery.TaskWorktreesCreate, request, fixtureCommandKey("retain-task-worktree")).(*protocol.TaskTree)
	newPath := filepath.Join(t.TempDir(), "moved")
	git("worktree", "move", "--", testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, newPath)

	requireUnavailable := func(releaseKey string) {
		t.Helper()
		list := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
		if len(list.Data) != 2 ||
			!slices.ContainsFunc(list.Data, func(task protocol.TaskTree) bool { return task.ID == moved.ID && !task.Available }) ||
			!slices.ContainsFunc(list.Data, func(task protocol.TaskTree) bool { return task.ID == retained.ID && task.Available }) {
			t.Fatalf("worktree catalog lost the retained and moved entries: %+v", list.Data)
		}
		release := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: moved.ID, Version: moved.Version},
			protocol.CommandOptions{IdempotencyKey: releaseKey})
		if !errors.Is(release.Failure, protocol.ErrWorkspaceChanged) {
			t.Fatalf("release did not report the moved checkout (%s): %v", releaseKey, release.Failure)
		}
	}

	requireUnavailable("release-moved-without-replacement")
	if err := os.Mkdir(testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, 0o700); err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, "notes.txt")
	const notes = "keep these notes"
	if err := os.WriteFile(replacement, []byte(notes), 0o600); err != nil {
		t.Fatal(err)
	}
	requireUnavailable("release-plain-replacement")
	contents, err := os.ReadFile(replacement)
	if err != nil || string(contents) != notes {
		t.Fatalf("replacement directory lost its contents: %q, %v", contents, err)
	}
	if err := os.Rename(testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, filepath.Join(t.TempDir(), "notes")); err != nil {
		t.Fatal(err)
	}
	git("worktree", "add", "--quiet", "--detach", "--", testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, moved.BaseCommit)
	requireUnavailable("release-unowned-git-replacement")
	if _, err := os.Stat(filepath.Join(testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath, ".git")); err != nil {
		t.Fatalf("replacement worktree lost its Git checkout: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newPath, ".git")); err != nil {
		t.Fatalf("moved worktree lost its Git checkout: %v", err)
	}
	git("worktree", "remove", "--", testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath)
	git("worktree", "remove", "--", newPath)
	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: moved.ID, Version: moved.Version}, "release-after-native-removal")
	list := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(list.Data) != 1 || list.Data[0].ID != retained.ID || !list.Data[0].Available {
		t.Fatalf("catalog after Git removed the moved checkout = %+v", list.Data)
	}
}

func TestTaskWorktreePreviewDoesNotNeedMutationAdmission(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const name = "handoff.txt"
	if err := os.WriteFile(filepath.Join(source, name), []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", name)
	git("commit", "--quiet", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), fixtureCommandKey("create-preview-task")).(*protocol.TaskTree)
	if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, name), []byte("handoff\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	query := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	expected := r.must(delivery.TaskWorktreesPreview, query, "").(*protocol.Handoff)
	apply := protocol.HandoffRequest{Preview: expected.Preview, Digest: expected.Digest}

	for _, target := range []struct{ name, path string }{
		{"source", testWorkspace(t, r.api, task.SourceID).Root.HostPath}, {"task", testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath},
	} {
		t.Run(target.name, func(t *testing.T) {
			release, acquired, err := r.application.admissions.AcquireWorkingTreeMutation(target.path)
			if err != nil || !acquired {
				t.Fatalf("reserve working tree %q: acquired=%t, %v", target.path, acquired, err)
			}
			defer release()
			meta := protocol.CommandOptions{}
			observed := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesPreview, query, meta)
			if observed.Failure != nil {
				t.Fatalf("read handoff while %s is reserved: %v", target.name, observed.Failure)
			}
			got := observed.Value.(*protocol.Handoff)
			if got.Digest != expected.Digest || got.Patch.SHA256 != expected.Patch.SHA256 {
				t.Fatalf("reservation changed the handoff preview: %+v", got)
			}
			meta.IdempotencyKey = fixtureCommandKey("apply-with-reserved-") + target.name
			blocked := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesApply, apply, meta)
			if !errors.Is(blocked.Failure, protocol.ErrTaskNotReady) {
				t.Fatalf("handoff could write while %s is reserved: %v", target.name, blocked.Failure)
			}
			if got := git("diff", "--cached", "--", name); got != "" {
				t.Fatalf("preview or refused handoff modified the index: %q", got)
			}
		})
	}
	r.must(delivery.TaskWorktreesApply, apply, "apply-without-reservation")
	if got := git("show", ":"+name); got != "handoff" {
		t.Fatalf("confirmed handoff staged %q, want handoff", got)
	}
}

func taskCreation(t *testing.T, r *poMCPRuntime, sourceID, base, setup string) protocol.CreateTaskRequest {
	t.Helper()
	checkout, err := r.api.query[*protocol.Checkout](t.Context(), "workspaces.checkout", protocol.WorkspaceRequest{WorkspaceID: sourceID})
	if err != nil || checkout == nil {
		t.Fatalf("task source %q: %+v, %v", sourceID, checkout, err)
	}
	return protocol.CreateTaskRequest{SourceID: sourceID, Base: base, Revision: checkout.Revision, Setup: setup}
}

func readTaskPatch(t *testing.T, r *poMCPRuntime, preview *protocol.Handoff) string {
	t.Helper()
	content, err := r.Endpoint().ReadContent(t.Context(), preview.Patch.Ref)
	if err != nil || protocol.ContentDigest(content.Data) != preview.Patch.SHA256 {
		t.Fatalf("reviewed patch: %v", err)
	}
	return string(content.Data)
}

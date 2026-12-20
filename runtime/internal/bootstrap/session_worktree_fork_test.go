package bootstrap

import (
	"context"
	"errors"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestForkUsesTheConfirmedSessionWorkspace(t *testing.T) {
	source := t.TempDir()
	destination := t.TempDir()
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	defer r.close()
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
		Title: "parent", WorkspaceID: testWorkspaceID(t, r.api, source),
	}, "create-fork-parent").(*protocol.SessionInfo)
	moved := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: parent.ID, Version: parent.Version,
		WorkspaceID: protocol.Set(testWorkspaceID(t, r.api, destination)),
	}, "move-fork-parent").(*protocol.Session)

	const method delivery.Name = "history.fork"
	request := protocol.ForkSessionRequest{SessionID: parent.ID, ExpectedWorkspacePath: testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath}
	if result := r.invoke(method, request, "stale-fork-folder"); !errors.Is(result.Failure, protocol.ErrRevisionConflict) {
		t.Fatalf("fork accepted a folder the user did not confirm: %+v", result)
	}
	request.ExpectedWorkspacePath = testWorkspace(t, r.api, moved.WorkspaceID).Root.HostPath
	fork := r.must(method, request, "current-fork-folder").(*protocol.Session)
	if fork.ID == moved.ID || fork.WorkspaceID != moved.WorkspaceID {
		t.Fatalf("fork does not use the confirmed folder: %+v", fork)
	}
}

func TestTaskWorktreesForkPreviewBindsHistoryHeadAndUncommittedFiles(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const trackedFile = "tracked.txt"
	tracked := filepath.Join(source, trackedFile)
	indexTime := time.Unix(1_700_000_000, 0)
	git("config", "core.trustctime", "false")
	write(trackedFile, "base\n")
	if err := os.Chtimes(tracked, indexTime, indexTime); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "--quiet", "-m", "initial snapshot")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, r.api, source), Title: "original history",
	}, "worktree-fork-source").(*protocol.SessionInfo)
	_, events, err := r.api.startObserved(t.Context(), parent.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Keep this completed history"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "source session history")
	request := protocol.PreviewSessionForkRequest{SessionID: parent.ID}
	const previewMethod delivery.Name = "history.preview"
	// Matching size and cached file times require Git to check the bytes against the original index time.
	write(trackedFile, "caf\xe9\n")
	index := git("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err := errors.Join(os.Chtimes(tracked, indexTime, indexTime), os.Chtimes(index, indexTime, indexTime)); err != nil {
		t.Fatal(err)
	}
	badPatch := r.Endpoint().Invoke(t.Context(), previewMethod, request, protocol.CallMetadata{})
	if !errors.Is(badPatch.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("fork preview accepted a patch that cannot be rendered losslessly: %+v", badPatch)
	}
	write("tracked.txt", "after\n")
	write("a-untracked.txt", "carried addition\n")
	preview := func() *protocol.SessionForkPreview {
		t.Helper()
		return r.must(previewMethod, request, "").(*protocol.SessionForkPreview)
	}
	fork := func(confirmation protocol.ForkWorktreeConfirmation, key string) protocol.OperationResult {
		t.Helper()
		return r.Endpoint().Invoke(t.Context(), delivery.Name("history.fork"), protocol.ForkSessionRequest{
			SessionID: parent.ID, Worktree: &confirmation,
		}, protocol.CallMetadata{IdempotencyKey: key})
	}
	stale := preview()
	if stale.Runs == 0 || stale.Messages == 0 || stale.FromRunID == "" || stale.Source.Path != testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath ||
		stale.Destination.Path == source || stale.Head != git("rev-parse", "HEAD") || !strings.Contains(stale.Patch, "carried addition") {
		t.Fatalf("preview does not describe the original history and local changes: %+v", stale)
	}
	if _, err := os.Stat(stale.Destination.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preview created its proposed worktree: %v", err)
	}
	write("tracked.txt", "edited after preview\n")
	if result := fork(stale.Worktree, "refuse-stale-worktree-fork"); !errors.Is(result.Failure, protocol.ErrRevisionConflict) {
		t.Fatalf("stale worktree fork was not refused: %+v", result)
	}
	ctx, cancel := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	defer cancel()
	_, eventsChanged, err := r.api.SubscribeRuntime(ctx, protocol.RuntimeSubscribeRequest{
		Topics: []protocol.RuntimeTopic{protocol.TopicTaskWorktreesChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	nextChange, stopWatching := iter.Pull2(eventsChanged)
	defer stopWatching()
	current := preview()
	const key = "confirm-the-original-worktree-fork"
	result := fork(current.Worktree, key)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	child := result.Value.(*protocol.Session)
	change, err, ok := nextChange()
	stopWatching()
	if err != nil || !ok || change.Type != protocol.RuntimeTaskWorktreesChanged {
		t.Fatalf("fork did not publish its committed task catalog change: %+v, %v", change, err)
	}
	if child.ID == parent.ID || testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath != current.Destination.Path {
		t.Fatalf("the fork does not own the previewed worktree: %+v", child)
	}
	for file, want := range map[string]string{"tracked.txt": "edited after preview\n", "a-untracked.txt": "carried addition\n"} {
		content, err := os.ReadFile(filepath.Join(testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath, file))
		if err != nil || string(content) != want {
			t.Fatalf("fork copy of %s = %q, %v", file, content, err)
		}
	}
	if items, err := r.api.GetSessionSnapshot(t.Context(), protocol.GetSessionSnapshotRequest{SessionID: child.ID}); err != nil || items.Info.Current.Latest == nil {
		t.Fatalf("fork lost its retained history: %+v, %v", items, err)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	replay := fork(current.Worktree, key)
	if replay.Failure != nil || replay.Value.(*protocol.Session).ID != child.ID {
		t.Fatalf("repeat confirmation replaced its Session: %+v", replay)
	}
	if again := fork(current.Worktree, "a-second-confirmation-is-not-a-new-fork"); !errors.Is(again.Failure, protocol.ErrRevisionConflict) {
		t.Fatalf("another command created a second Session for the preview: %+v", again)
	}
	worktrees := r.must(delivery.TaskWorktreesList, protocol.TaskWorktreeCatalogRequest{}, "").(*protocol.TaskWorktreeCatalog)
	if len(worktrees.Tasks) != 1 || worktrees.Tasks[0].Workspace.Path != testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath || !worktrees.Tasks[0].Available {
		t.Fatalf("worktree receipt replaced or leaked a checkout: %+v", worktrees)
	}
	if git("status", "--porcelain") != "M tracked.txt\n?? a-untracked.txt" {
		t.Fatal("fork altered the source repository index")
	}
}

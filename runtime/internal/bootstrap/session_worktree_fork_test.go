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
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		Title: "parent", WorkspaceID: testWorkspaceID(t, r.api, source),
	}}, fixtureCommandKey("create-fork-parent")).(*protocol.SessionInfo)
	selection := historyProposal(t, r.Endpoint(), parent.ID, "", protocol.HistoryFork)
	selection.SourceVersion = parent.Version
	request := protocol.Confirmation{Preview: reviewChange(t, r.Endpoint(), selection).Preview}
	moved := r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: parent.ID, Version: parent.Version,
		WorkspaceID: protocol.Set(testWorkspaceID(t, r.api, destination)),
	}, fixtureCommandKey("move-fork-parent")).(*protocol.Session)

	if result := r.invoke("history.preview", selection, ""); !errors.Is(result.Failure, protocol.ErrVersionConflict) {
		t.Fatalf("preview accepted a stale source workspace: %+v", result)
	}
	const method delivery.Name = "history.fork"
	if result := r.invoke(method, request, fixtureCommandKey("stale-fork-folder")); !errors.Is(result.Failure, protocol.ErrVersionConflict) {
		t.Fatalf("fork accepted a folder the user did not confirm: %+v", result)
	}
	request.Preview = reviewFork(t, r.Endpoint(), moved.ID, "", "", false).Preview
	fork := r.must(method, request, fixtureCommandKey("current-fork-folder")).(*protocol.Forked).Session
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
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, source), Title: "original history",
	}}, fixtureCommandKey("worktree-fork-source")).(*protocol.SessionInfo)
	_, events, err := r.api.startObserved(t.Context(), parent.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Keep this completed history"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitBoundary(t, events, "source session history")
	request := historyProposal(t, r.Endpoint(), parent.ID, "", protocol.HistoryFork)
	request.NewTask = true
	const previewMethod delivery.Name = "history.preview"
	// Matching size and cached file times require Git to check the bytes against the original index time.
	write(trackedFile, "caf\xe9\n")
	index := git("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err := errors.Join(os.Chtimes(tracked, indexTime, indexTime), os.Chtimes(index, indexTime, indexTime)); err != nil {
		t.Fatal(err)
	}
	badPatch := r.Endpoint().Invoke(t.Context(), previewMethod, request, protocol.CommandOptions{})
	if !errors.Is(badPatch.Failure, protocol.ErrInvalidParams) {
		t.Fatalf("fork preview accepted a patch that cannot be rendered losslessly: %+v", badPatch)
	}
	write("tracked.txt", "after\n")
	write("a-untracked.txt", "carried addition\n")
	preview := func() *protocol.HistoryPreview {
		t.Helper()
		return r.must(previewMethod, request, "").(*protocol.HistoryPreview)
	}
	fork := func(review *protocol.HistoryPreview, key string) protocol.OperationResult {
		t.Helper()
		return r.Endpoint().Invoke(t.Context(), "history.fork", protocol.Confirmation{Preview: review.Preview}, protocol.CommandOptions{IdempotencyKey: key})
	}
	stale := preview()
	if stale.Worktree == nil || stale.Worktree.PlannedRoot == nil {
		t.Fatal("no proposed tree")
	}
	patch, err := r.Endpoint().ReadContent(t.Context(), stale.Worktree.Patch.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Retained == 0 || len(stale.AffectedRoots) == 0 || stale.Worktree.Task.SourceID != parent.WorkspaceID || stale.Worktree.PlannedRoot.HostPath == source || stale.Worktree.Target.Head != git("rev-parse", "HEAD") || !strings.Contains(string(patch.Data), "carried addition") {
		t.Fatalf("preview does not describe the original history and local changes: %+v", stale)
	}
	if _, err := os.Stat(stale.Worktree.PlannedRoot.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preview created its proposed worktree: %v", err)
	}
	write("tracked.txt", "edited after preview\n")
	if result := fork(stale, "refuse-stale-worktree-fork"); !errors.Is(result.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("stale worktree fork was not refused: %+v", result)
	}
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	_, eventsChanged, err := r.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicTasks}},
	})
	if err != nil {
		t.Fatal(err)
	}
	nextChange, stopWatching := iter.Pull2(eventsChanged)
	defer stopWatching()
	current := preview()
	const key = "confirm-the-original-worktree-fork"
	result := fork(current, key)
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	child := result.Value.(*protocol.Forked).Session
	change, err, ok := nextChange()
	stopWatching()
	if err != nil || !ok || change.Invalidate == nil || change.Invalidate.Topic.Name != protocol.TopicTasks {
		t.Fatalf("fork did not publish its committed task catalog change: %+v, %v", change, err)
	}
	if child.ID == parent.ID || testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath != current.Worktree.PlannedRoot.HostPath {
		t.Fatalf("the fork does not own the previewed worktree: %+v", child)
	}
	for file, want := range map[string]string{"tracked.txt": "edited after preview\n", "a-untracked.txt": "carried addition\n"} {
		content, err := os.ReadFile(filepath.Join(testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath, file))
		if err != nil || string(content) != want {
			t.Fatalf("fork copy of %s = %q, %v", file, content, err)
		}
	}
	if items, err := r.api.query[*protocol.SessionView](t.Context(), "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: child.ID}); err != nil || items.Info.LastRootID == "" {
		t.Fatalf("fork lost its retained history: %+v, %v", items, err)
	}
	r = reopenPluginRuntime(t, r, &cfg)
	replay := fork(current, key)
	if replay.Failure != nil || replay.Value.(*protocol.Forked).Session.ID != child.ID {
		t.Fatalf("repeat confirmation replaced its Session: %+v", replay)
	}
	if again := fork(current, "a-second-confirmation-is-not-a-new-fork"); !errors.Is(again.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("another command created a second Session for the preview: %+v", again)
	}
	worktrees := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(worktrees.Data) != 1 || worktrees.Data[0].WorkspaceID != child.WorkspaceID || !worktrees.Data[0].Available {
		t.Fatalf("worktree receipt replaced or leaked a checkout: %+v", worktrees)
	}
	if git("status", "--porcelain") != "M tracked.txt\n?? a-untracked.txt" {
		t.Fatal("fork altered the source repository index")
	}
}

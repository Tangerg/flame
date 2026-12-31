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
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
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
	if hidden, err := r.Endpoint().ReadContent(t.Context(), request.Preview.ID); !errors.Is(err, protocol.ErrContentGone) || len(hidden.Data) != 0 || hidden.Ref != "" {
		t.Fatalf("private preview lookup returned %d bytes, %v", len(hidden.Data), err)
	}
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
		if err := os.WriteFile(filepath.Join(source, name), []byte(text), 0o600); err != nil {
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
	home := cfg.stores.DataDirectory
	execRuntimeSQL(t, home, `CREATE TRIGGER refuse_fork_preview BEFORE INSERT ON staged_content
    WHEN NEW.purpose = 'private.history.fork' BEGIN SELECT RAISE(ABORT, 'preview refused'); END`)
	if result := r.Endpoint().Invoke(t.Context(), previewMethod, request, protocol.CommandOptions{}); !errors.Is(result.Failure, protocol.ErrInternal) {
		t.Fatalf("failed preview returned %v", result.Failure)
	}
	execRuntimeSQL(t, home, "DROP TRIGGER refuse_fork_preview")
	db, err := persistencefixture.OpenRawSQL(home)
	if err != nil {
		t.Fatal(err)
	}
	var orphan bool
	err = db.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT 1 FROM staged_content WHERE name='worktree.patch')`).Scan(&orphan)
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	if orphan {
		t.Fatal("failed preview left an unreachable worktree patch")
	}
	stale := preview()
	if stale.Worktree == nil || stale.Worktree.PlannedRoot.HostPath == "" {
		t.Fatal("no proposed tree")
	}
	patch, err := r.Endpoint().ReadContent(t.Context(), stale.Worktree.Patch.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Retained == 0 || len(stale.AffectedRoots) == 0 || stale.Worktree.Source.WorkspaceID != parent.WorkspaceID || stale.Worktree.PlannedRoot.HostPath == source || stale.Worktree.Source.Head != git("rev-parse", "HEAD") || !strings.Contains(string(patch.Data), "carried addition") {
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
	if items, err := r.api.query[*protocol.SessionView](t.Context(), "sessions.snapshot", protocol.GetSessionSnapshotRequest{SessionID: child.ID}); err != nil || items.Info.LastRoot == nil {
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

func TestTaskForkUsesTheCheckoutContainingTheSessionDirectory(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	child := filepath.Join(source, "app")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	defer r.close()
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, child),
	}}, fixtureCommandKey("nested-parent")).(*protocol.SessionInfo)
	proposal := historyProposal(t, r.Endpoint(), parent.ID, "", protocol.HistoryFork)
	proposal.NewTask = true
	r.mustFail("history.preview", proposal, "", protocol.ErrInvalidParams)

	git("commit", "--quiet", "--allow-empty", "-m", "base")
	repositoryID := testWorkspace(t, r.api, parent.WorkspaceID).RepositoryID
	review := reviewFork(t, r.Endpoint(), parent.ID, "", "", true)
	if tree := review.Worktree; tree == nil || tree.Source.WorkspaceID != repositoryID {
		t.Fatalf("preview did not target the containing checkout: %+v", tree)
	}

	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: parent.ID, Version: parent.Version, Title: new("renamed after review"),
	}, fixtureCommandKey("rename-before-task-fork"))
	r.mustFail("history.fork", protocol.Confirmation{Preview: review.Preview}, fixtureCommandKey("stale-nested-session"), protocol.ErrVersionConflict)
	review = reviewFork(t, r.Endpoint(), parent.ID, "", "", true)

	const name = "shared.txt"
	if err := os.WriteFile(filepath.Join(source, name), []byte("root change"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.mustFail("history.fork", protocol.Confirmation{Preview: review.Preview}, fixtureCommandKey("stale-root-change"), protocol.ErrWorkspaceChanged)
	review = reviewFork(t, r.Endpoint(), parent.ID, "", "", true)
	fork := r.must("history.fork", protocol.Confirmation{Preview: review.Preview}, fixtureCommandKey("nested-confirm")).(*protocol.Forked).Session
	file := filepath.Join(testWorkspace(t, r.api, fork.WorkspaceID).Root.HostPath, name)
	if data, err := os.ReadFile(file); err != nil || string(data) != "root change" {
		t.Fatalf("forked root file = %q, %v", data, err)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{SourceID: repositoryID}, "").(*protocol.TreeCatalog)
	if len(catalog.Sources) != 1 || catalog.Sources[0].ID != repositoryID || len(catalog.Data) != 1 || catalog.Data[0].WorkspaceID != fork.WorkspaceID {
		t.Fatalf("fork is missing from its source checkout: %+v", catalog)
	}
	current := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: parent.ID}, "").(*protocol.SessionInfo)
	if current.WorkspaceID != parent.WorkspaceID {
		t.Fatalf("parent moved to %q", current.WorkspaceID)
	}
}

func TestStoredReviewKeepsItsPrivateBytes(t *testing.T) {
	cfg := testRuntimeConfig(t)
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
		SessionDestination: protocol.SessionDestination{Title: "Parent"},
	}, fixtureCommandKey("private-preview-session")).(*protocol.SessionInfo)
	request := protocol.Confirmation{Preview: reviewFork(t, r.Endpoint(), parent.ID, "", "", false).Preview}
	r.close()
	execRuntimeSQL(t, cfg.stores.DataDirectory, `UPDATE staged_content SET data=CAST(data || ' ' AS BLOB) WHERE purpose='private.history.fork'`)
	reopenTestStores(t, &cfg)
	r = poMCPOpen(t, cfg)
	hidden, err := r.Endpoint().ReadContent(t.Context(), request.Preview.ID)
	if !errors.Is(err, protocol.ErrContentGone) || len(hidden.Data) != 0 || hidden.Ref != "" {
		t.Errorf("private review exposed as %v", err)
	}
	r.mustFail("history.fork", request, fixtureCommandKey("damaged-preview-fork"), protocol.ErrInternal)
	page, err := r.api.query[*protocol.Page[protocol.SessionCard]](t.Context(), "sessions.list", protocol.ListSessionsRequest{})
	if err != nil || len(page.Data) != 1 || page.Data[0].ID != parent.ID {
		t.Fatalf("changed review produced a fork: %+v %v", page, err)
	}
}

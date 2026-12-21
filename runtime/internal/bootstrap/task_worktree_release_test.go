package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestTaskWorktreeReleaseUsesItsOwnGitRegistration(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), fixtureCommandKey("registration-parent")).(*protocol.TaskTree)
	child := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, parent.WorkspaceID, "HEAD", ""), fixtureCommandKey("registration-child")).(*protocol.TaskTree)
	if child.SourceID != parent.WorkspaceID {
		t.Fatalf("child source = %+v, want %+v", child.SourceID, parent.WorkspaceID)
	}

	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: parent.ID, Version: parent.Version}, "release-registration-parent")
	if _, err := os.Stat(testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("parent checkout survived release: %v", err)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 1 || catalog.Data[0].ID != child.ID || !catalog.Data[0].Available {
		t.Fatalf("child checkout lost its registration when its source was released: %+v", catalog.Data)
	}
	draft := filepath.Join(testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath, "draft.txt")
	const content = "unfinished work"
	if err := os.WriteFile(draft, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	dirty := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesRelease,
		protocol.TaskKey{TaskID: child.ID, Version: child.Version}, protocol.CommandOptions{IdempotencyKey: "release-registration-dirty-child"})
	if !errors.Is(dirty.Failure, protocol.ErrTaskInUse) {
		t.Fatalf("release with an untracked file = %+v, %v", dirty.Value, dirty.Failure)
	}
	if body, err := os.ReadFile(draft); err != nil || string(body) != content {
		t.Fatalf("refused release changed the untracked file: %q, %v", body, err)
	}
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: child.ID, Version: child.Version}, "release-registration-child")
	if _, err := os.Stat(testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("child checkout survived release: %v", err)
	}
	if registrations := git("worktree", "list", "--porcelain"); strings.Count(registrations, "worktree ") != 1 {
		t.Fatalf("Git retained a released checkout: %s", registrations)
	}
}

func TestTaskWorktreeReleaseRemovesRegistrationWithoutCheckout(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	git("config", "worktree.useRelativePaths", "true")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-checkout-that-disappears").(*protocol.TaskTree)
	if err := os.Remove(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath); err != nil {
		t.Fatal(err)
	}
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, "worktree "+testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath+"\n") {
		t.Fatalf("removing the directory did not leave a Git registration: %s", registrations)
	}

	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	const key = "release-missing-checkout"
	r.must(delivery.TaskWorktreesRelease, request, key)
	r.must(delivery.TaskWorktreesRelease, request, key)
	if registrations := git("worktree", "list", "--porcelain"); strings.Count(registrations, "worktree ") != 1 {
		t.Errorf("release acknowledged an existing Git registration: %s", registrations)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 0 {
		t.Errorf("release left the task in the catalog: %+v", catalog.Data)
	}
}

func TestTaskWorktreeReleaseReceiptIgnoresFilesOutsideCheckout(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-task-next-to-folder-metadata").(*protocol.TaskTree)
	metadata := filepath.Join(filepath.Dir(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath), ".DS_Store")
	const contents = "folder display preferences"
	if err := os.WriteFile(metadata, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	options := protocol.CommandOptions{IdempotencyKey: "release-task-next-to-folder-metadata"}
	result := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, request, options)
	if registrations := git("worktree", "list", "--porcelain"); strings.Contains(registrations, "worktree "+testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath+"\n") {
		t.Fatalf("Git still has the released checkout: %s", registrations)
	}
	if result.Failure != nil {
		t.Errorf("Git removed the checkout but release returned %v", result.Failure)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 0 {
		t.Errorf("release left a task in the catalog: %+v", catalog.Data)
	}
	if got, err := os.ReadFile(metadata); err != nil || string(got) != contents {
		t.Errorf("unrelated folder metadata = %q, %v; want %q", got, err, contents)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	replayed := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, request, options)
	if replayed.Failure != nil || !reflect.DeepEqual(replayed.Value, result.Value) {
		t.Fatalf("cold replay of the original release = %+v, %v; want %+v", replayed.Value, replayed.Failure, result.Value)
	}
}

func TestTaskWorktreeReleaseProtectsSessionBoundThroughCaseAlias(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-worktree-with-case-alias").(*protocol.TaskTree)
	alias := filepath.Join(filepath.Dir(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath), strings.ToUpper(filepath.Base(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath)))
	original, err := os.Stat(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath)
	if err != nil {
		t.Fatal(err)
	}
	aliased, err := os.Stat(alias)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the working volume is case-sensitive")
	}
	if err != nil || !os.SameFile(original, aliased) {
		t.Fatalf("case variant does not identify the checkout: %v", err)
	}

	bound := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, r.api, alias),
	}}, "bind-session-through-case-alias").(*protocol.SessionInfo)
	if bound.WorkspaceID != task.WorkspaceID {
		t.Errorf("workspace binding = %q; want Git checkout %q", testWorkspace(t, r.api, bound.WorkspaceID).Root.HostPath, testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath)
	}
	refused := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesRelease,
		protocol.TaskKey{TaskID: task.ID, Version: task.Version}, protocol.CommandOptions{IdempotencyKey: "release-worktree-with-case-alias"})
	if !errors.Is(refused.Failure, protocol.ErrTaskInUse) {
		t.Errorf("release with a case-aliased Session = %+v, %v; want workspace busy", refused.Value, refused.Failure)
	}
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, "worktree "+testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath+"\n") {
		t.Fatalf("Git removed the Session's checkout: %s", registrations)
	}
}

func TestTaskWorktreeReleaseProtectsSessionWhoseDirectoryWasRetargeted(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-worktree-for-retargeted-session").(*protocol.TaskTree)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	bound := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: testWorkspaceID(t, r.api, workspace)}},
		"bind-session-before-retargeting").(*protocol.SessionInfo)
	before := physicalWorkspacePath(t, workspace)
	if err := os.Rename(workspace, filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, workspace); err != nil {
		t.Fatal(err)
	}
	saved := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: bound.ID}, "").(*protocol.SessionInfo)
	current := testWorkspace(t, r.api, saved.WorkspaceID)
	if saved.WorkspaceID != bound.WorkspaceID || current.Root.HostPath != before || current.State != protocol.WorkspaceUnavailable || current.RepositoryID != "" {
		t.Fatalf("retargeted workspace = %+v; want original binding %q with no access to the replacement", current, bound.WorkspaceID)
	}

	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	refused := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesRelease, request,
		protocol.CommandOptions{IdempotencyKey: "release-retargeted-session-worktree"})
	if !errors.Is(refused.Failure, protocol.ErrTaskInUse) {
		t.Errorf("release with a retargeted Session = %+v, %v; want workspace busy", refused.Value, refused.Failure)
	}
	registration := "worktree " + testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath + "\n"
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, registration) {
		t.Fatalf("Git removed the retargeted Session's checkout: %s", registrations)
	}

	if err := os.Remove(workspace); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.TaskWorktreesRelease, request, "release-worktree-after-removing-alias")
	if registrations := git("worktree", "list", "--porcelain"); strings.Contains(registrations, registration) {
		t.Fatalf("Git retained the checkout after the Session's external path disappeared: %s", registrations)
	}
}

func TestTaskWorktreeReleaseFencesNewSessionBinding(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), fixtureCommandKey("release-binding-task")).(*protocol.TaskTree)
	original := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: task.SourceID}},
		fixtureCommandKey("session-outside-task")).(*protocol.SessionInfo)
	archive, err := r.api.exportArchive(t.Context(), original.ID)
	if err != nil {
		t.Fatal(err)
	}

	alias := filepath.Join(t.TempDir(), "task")
	if err := os.Symlink(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, alias); err != nil {
		t.Fatal(err)
	}
	confirmation := reviewArchive(t, r.Endpoint(), *archive, task.WorkspaceID)
	entered, proceed := armGit(beforeCheckoutReleasePreflight)

	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	release := make(chan protocol.OperationResult, 1)
	var requests sync.WaitGroup
	defer func() {
		cancel()
		requests.Wait()
	}()
	requests.Go(func() {
		release <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: task.ID, Version: task.Version},
			protocol.CommandOptions{IdempotencyKey: "release-before-session-binding"})
	})
	awaitTaskGitBoundary(t, ctx, entered, release)

	create := protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: task.WorkspaceID}}
	const createKey = "test-command-bind-during-release"
	opening := protocol.StartRunRequest{
		Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
			WorkspaceID: task.WorkspaceID}},
		},
		Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "Begin in the task checkout"}},
	}
	for _, binding := range []struct {
		method  delivery.Name
		request any
		key     string
		refusal error
	}{
		{delivery.SessionsCreate, create, createKey, protocol.ErrWorkspaceUnavailable},
		{delivery.SessionsUpdate, protocol.UpdateSessionRequest{
			SessionID: original.ID, Version: original.Version, WorkspaceID: protocol.Set(testWorkspaceID(t, r.api, alias)),
		}, "relocate-during-release", protocol.ErrBindingInvalid},
		{"history.restore", confirmation, "import-during-release", protocol.ErrPreviewChanged},
		{delivery.RunsStart, opening, "open-during-release", protocol.ErrSessionBusy},
	} {
		result := r.Endpoint().Invoke(ctx, binding.method, binding.request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey(binding.key)})
		if !errors.Is(result.Failure, binding.refusal) {
			t.Errorf("%s during Git removal = %+v, %v; want %v", binding.method, result.Value, result.Failure, binding.refusal)
		}
	}
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: task.SourceID}}, "bind-independent-source")
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-release:
		if result.Failure != nil {
			t.Fatalf("release did not finish: %v", result.Failure)
		}
	case <-ctx.Done():
		t.Fatalf("waiting for Git worktree removal: %v", ctx.Err())
	}
	if _, err := os.Stat(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("release did not remove the checkout: %v", err)
	}
	surviving, err := r.api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: original.ID})
	if err != nil || surviving.WorkspaceID != original.WorkspaceID || surviving.Version != original.Version {
		t.Fatalf("source Session after refused relocation and import = %+v, %v; want %+v", surviving, err, original)
	}
	replayed := r.Endpoint().Invoke(ctx, delivery.SessionsCreate, create, protocol.CommandOptions{IdempotencyKey: createKey})
	if !errors.Is(replayed.Failure, protocol.ErrWorkspaceUnavailable) || !replayed.Failure.Recorded() {
		t.Fatalf("recorded binding refusal after checkout removal = %+v, %v", replayed.Value, replayed.Failure)
	}
	fresh := r.Endpoint().Invoke(ctx, delivery.RunsStart, opening, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("open-after-release")})
	if !errors.Is(fresh.Failure, protocol.ErrWorkspaceUnavailable) {
		t.Fatalf("new Run opening after checkout removal = %+v, %v", fresh.Value, fresh.Failure)
	}
}

func TestTaskWorktreeForkCannotInheritReleasedWorkspace(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	type pauseForkSnapshot struct{}
	captured := make(chan struct{})
	resume := make(chan struct{})
	read := cfg.stores.ReadSnapshot
	cfg.stores.ReadSnapshot = func(ctx context.Context, load func(context.Context) error) error {
		err := read(ctx, load)
		if err != nil || ctx.Value(pauseForkSnapshot{}) == nil {
			return err
		}
		close(captured)
		select {
		case <-resume:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), fixtureCommandKey("fork-release-task")).(*protocol.TaskTree)
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{WorkspaceID: task.WorkspaceID}},
		fixtureCommandKey("fork-release-parent")).(*protocol.SessionInfo)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	forked := make(chan protocol.OperationResult, 1)
	var request sync.WaitGroup
	defer func() {
		cancel()
		request.Wait()
	}()
	const forkMethod delivery.Name = "history.fork"
	input := protocol.Confirmation{Preview: reviewFork(t, r.Endpoint(), parent.ID, "", "", false).Preview}
	request.Go(func() {
		paused := context.WithValue(ctx, pauseForkSnapshot{}, true)
		forked <- r.Endpoint().Invoke(paused, forkMethod, input, protocol.CommandOptions{IdempotencyKey: "fork-before-relocation"})
	})
	select {
	case <-captured:
	case result := <-forked:
		t.Fatalf("fork settled before reading its parent snapshot: %+v, %v", result.Value, result.Failure)
	case <-ctx.Done():
		t.Fatalf("fork did not reach its parent snapshot: %v", ctx.Err())
	}
	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: parent.ID, Version: parent.Version, WorkspaceID: protocol.Set(task.SourceID),
	}, fixtureCommandKey("relocate-fork-parent"))
	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "release-fork-workspace")
	close(resume)
	select {
	case result := <-forked:
		if !errors.Is(result.Failure, protocol.ErrVersionConflict) {
			t.Fatalf("fork from the old workspace = %+v, %v; want revision conflict", result.Value, result.Failure)
		}
	case <-ctx.Done():
		t.Fatalf("fork did not verify the committed parent workspace: %v", ctx.Err())
	}
	child := r.must(forkMethod, protocol.Confirmation{Preview: reviewFork(t, r.Endpoint(), parent.ID, "", "", false).Preview}, fixtureCommandKey("fork-after-relocation")).(*protocol.Forked).Session
	if child.WorkspaceID != task.SourceID {
		t.Fatalf("fork after relocation bound to %+v; want %+v", child.WorkspaceID, task.SourceID)
	}
}

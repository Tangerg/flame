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
	parent := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "target",
	}, "registration-parent").(*protocol.TaskWorktree)
	child := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: parent.Workspace, Base: "HEAD",
	}, "registration-child").(*protocol.TaskWorktree)
	if child.Source != parent.Workspace {
		t.Fatalf("child source = %+v, want %+v", child.Source, parent.Workspace)
	}

	r.must(delivery.TaskWorktreesRelease, protocol.TaskWorktreeRequest{ID: parent.ID}, "release-registration-parent")
	if _, err := os.Stat(parent.Workspace.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("parent checkout survived release: %v", err)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.TaskWorktreeCatalogRequest{}, "").(*protocol.TaskWorktreeCatalog)
	if len(catalog.Tasks) != 1 || catalog.Tasks[0].ID != child.ID || !catalog.Tasks[0].Available {
		t.Fatalf("child checkout lost its registration when its source was released: %+v", catalog.Tasks)
	}
	draft := filepath.Join(child.Workspace.Path, "draft.txt")
	const content = "unfinished work"
	if err := os.WriteFile(draft, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	dirty := r.Endpoint().Invoke(protocolLifecycleContext(t.Context()), delivery.TaskWorktreesRelease,
		protocol.TaskWorktreeRequest{ID: child.ID}, protocol.CallMetadata{IdempotencyKey: "release-registration-dirty-child"})
	if !errors.Is(dirty.Failure, protocol.ErrRevisionConflict) {
		t.Fatalf("release with an untracked file = %+v, %v", dirty.Value, dirty.Failure)
	}
	if body, err := os.ReadFile(draft); err != nil || string(body) != content {
		t.Fatalf("refused release changed the untracked file: %q, %v", body, err)
	}
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	r.must(delivery.TaskWorktreesRelease, protocol.TaskWorktreeRequest{ID: child.ID}, "release-registration-child")
	if _, err := os.Stat(child.Workspace.Path); !errors.Is(err, os.ErrNotExist) {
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
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-checkout-that-disappears").(*protocol.TaskWorktree)
	if err := os.Remove(filepath.Join(task.Workspace.Path, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(task.Workspace.Path); err != nil {
		t.Fatal(err)
	}
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, "worktree "+task.Workspace.Path+"\n") {
		t.Fatalf("removing the directory did not leave a Git registration: %s", registrations)
	}

	request := protocol.TaskWorktreeRequest{ID: task.ID}
	const key = "release-missing-checkout"
	r.must(delivery.TaskWorktreesRelease, request, key)
	r.must(delivery.TaskWorktreesRelease, request, key)
	if registrations := git("worktree", "list", "--porcelain"); strings.Count(registrations, "worktree ") != 1 {
		t.Errorf("release acknowledged an existing Git registration: %s", registrations)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.TaskWorktreeCatalogRequest{}, "").(*protocol.TaskWorktreeCatalog)
	if len(catalog.Tasks) != 0 {
		t.Errorf("release left the task in the catalog: %+v", catalog.Tasks)
	}
}

func TestTaskWorktreeReleaseReceiptIgnoresFilesOutsideCheckout(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-task-next-to-folder-metadata").(*protocol.TaskWorktree)
	metadata := filepath.Join(filepath.Dir(task.Workspace.Path), ".DS_Store")
	const contents = "folder display preferences"
	if err := os.WriteFile(metadata, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx := protocolLifecycleContext(t.Context())
	request := protocol.TaskWorktreeRequest{ID: task.ID}
	options := protocol.CallMetadata{IdempotencyKey: "release-task-next-to-folder-metadata"}
	result := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, request, options)
	if registrations := git("worktree", "list", "--porcelain"); strings.Contains(registrations, "worktree "+task.Workspace.Path+"\n") {
		t.Fatalf("Git still has the released checkout: %s", registrations)
	}
	if result.Failure != nil {
		t.Errorf("Git removed the checkout but release returned %v", result.Failure)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.TaskWorktreeCatalogRequest{}, "").(*protocol.TaskWorktreeCatalog)
	if len(catalog.Tasks) != 0 {
		t.Errorf("release left a task in the catalog: %+v", catalog.Tasks)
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
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-worktree-with-case-alias").(*protocol.TaskWorktree)
	alias := filepath.Join(filepath.Dir(task.Workspace.Path), strings.ToUpper(filepath.Base(task.Workspace.Path)))
	original, err := os.Stat(task.Workspace.Path)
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

	bound := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{
		WorkspaceID: testWorkspaceID(t, r.api, alias),
	}, "bind-session-through-case-alias").(*protocol.SessionInfo)
	if bound.WorkspaceID != testWorkspaceID(t, r.api, task.Workspace.Path) {
		t.Errorf("workspace binding = %q; want Git checkout %q", testWorkspace(t, r.api, bound.WorkspaceID).Root.HostPath, task.Workspace.Path)
	}
	refused := r.Endpoint().Invoke(protocolLifecycleContext(t.Context()), delivery.TaskWorktreesRelease,
		protocol.TaskWorktreeRequest{ID: task.ID}, protocol.CallMetadata{IdempotencyKey: "release-worktree-with-case-alias"})
	if !errors.Is(refused.Failure, protocol.ErrSessionBusy) {
		t.Errorf("release with a case-aliased Session = %+v, %v; want workspace busy", refused.Value, refused.Failure)
	}
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, "worktree "+task.Workspace.Path+"\n") {
		t.Fatalf("Git removed the Session's checkout: %s", registrations)
	}
}

func TestTaskWorktreeReleaseProtectsSessionWhoseDirectoryWasRetargeted(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-worktree-for-retargeted-session").(*protocol.TaskWorktree)
	root := t.TempDir()
	workspace := protocol.WorkspaceRef{Path: filepath.Join(root, "workspace")}
	if err := os.Mkdir(workspace.Path, 0o700); err != nil {
		t.Fatal(err)
	}
	bound := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, workspace.Path)},
		"bind-session-before-retargeting").(*protocol.SessionInfo)
	before := physicalWorkspacePath(t, workspace.Path)
	if err := os.Rename(workspace.Path, filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(task.Workspace.Path, workspace.Path); err != nil {
		t.Fatal(err)
	}
	saved := r.must(delivery.SessionsGet, protocol.GetSessionRequest{SessionID: bound.ID}, "").(*protocol.SessionInfo)
	current := testWorkspace(t, r.api, saved.WorkspaceID)
	if saved.WorkspaceID != bound.WorkspaceID || current.Root.HostPath != before || current.State != protocol.WorkspaceUnavailable || current.RepositoryID != "" {
		t.Fatalf("retargeted workspace = %+v; want original binding %q with no access to the replacement", current, bound.WorkspaceID)
	}

	request := protocol.TaskWorktreeRequest{ID: task.ID}
	refused := r.Endpoint().Invoke(protocolLifecycleContext(t.Context()), delivery.TaskWorktreesRelease, request,
		protocol.CallMetadata{IdempotencyKey: "release-retargeted-session-worktree"})
	if !errors.Is(refused.Failure, protocol.ErrSessionBusy) {
		t.Errorf("release with a retargeted Session = %+v, %v; want workspace busy", refused.Value, refused.Failure)
	}
	registration := "worktree " + task.Workspace.Path + "\n"
	if registrations := git("worktree", "list", "--porcelain"); !strings.Contains(registrations, registration) {
		t.Fatalf("Git removed the retargeted Session's checkout: %s", registrations)
	}

	if err := os.Remove(workspace.Path); err != nil {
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
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "target",
	}, "release-binding-task").(*protocol.TaskWorktree)
	original := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, task.Source.Path)},
		"session-outside-task").(*protocol.SessionInfo)
	archive, err := r.api.ExportSession(t.Context(), protocol.ExportSessionRequest{SessionID: original.ID})
	if err != nil {
		t.Fatal(err)
	}

	alias := filepath.Join(t.TempDir(), "task")
	if err := os.Symlink(task.Workspace.Path, alias); err != nil {
		t.Fatal(err)
	}
	archive.Artifact.Session.Workspace = task.Workspace
	entered, proceed := armGit(beforeCheckoutReleasePreflight)

	ctx, cancel := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	release := make(chan protocol.OperationResult, 1)
	var requests sync.WaitGroup
	defer func() {
		cancel()
		requests.Wait()
	}()
	requests.Go(func() {
		release <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, protocol.TaskWorktreeRequest{ID: task.ID},
			protocol.CallMetadata{IdempotencyKey: "release-before-session-binding"})
	})
	awaitTaskGitBoundary(t, ctx, entered, release)

	create := protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, task.Workspace.Path)}
	const createKey = "bind-during-release"
	opening := protocol.StartRunRequest{
		Target: protocol.StartTarget{Kind: protocol.StartNew, Opening: &protocol.CreateSessionRequest{
			WorkspaceID: testWorkspaceID(t, r.api, task.Workspace.Path)},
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
		}, "relocate-during-release", protocol.ErrWorkspaceUnavailable},
		{delivery.SessionsImport, protocol.ImportSessionRequest{Artifact: *archive.Artifact}, "import-during-release", protocol.ErrWorkspaceUnavailable},
		{delivery.RunsStart, opening, "open-during-release", protocol.ErrSessionBusy},
	} {
		result := r.Endpoint().Invoke(ctx, binding.method, binding.request, protocol.CallMetadata{IdempotencyKey: binding.key})
		if !errors.Is(result.Failure, binding.refusal) {
			t.Errorf("%s during Git removal = %+v, %v; want %v", binding.method, result.Value, result.Failure, binding.refusal)
		}
	}
	r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, task.Source.Path)}, "bind-independent-source")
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
	if _, err := os.Stat(task.Workspace.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("release did not remove the checkout: %v", err)
	}
	surviving, err := r.api.GetSession(ctx, original.ID)
	if err != nil || surviving.WorkspaceID != original.WorkspaceID || surviving.Version != original.Version {
		t.Fatalf("source Session after refused relocation and import = %+v, %v; want %+v", surviving, err, original)
	}
	replayed := r.Endpoint().Invoke(ctx, delivery.SessionsCreate, create, protocol.CallMetadata{IdempotencyKey: createKey})
	if !errors.Is(replayed.Failure, protocol.ErrWorkspaceUnavailable) || !replayed.Failure.RPCData().RecordedOutcome {
		t.Fatalf("recorded binding refusal after checkout removal = %+v, %v", replayed.Value, replayed.Failure)
	}
	fresh := r.Endpoint().Invoke(ctx, delivery.RunsStart, opening, protocol.CallMetadata{IdempotencyKey: "open-after-release"})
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
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "target",
	}, "fork-release-task").(*protocol.TaskWorktree)
	parent := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{WorkspaceID: testWorkspaceID(t, r.api, task.Workspace.Path)},
		"fork-release-parent").(*protocol.SessionInfo)
	ctx, cancel := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	forked := make(chan protocol.OperationResult, 1)
	var request sync.WaitGroup
	defer func() {
		cancel()
		request.Wait()
	}()
	const forkMethod delivery.Name = "history.fork"
	input := protocol.ForkSessionRequest{SessionID: parent.ID}
	request.Go(func() {
		paused := context.WithValue(ctx, pauseForkSnapshot{}, true)
		forked <- r.Endpoint().Invoke(paused, forkMethod, input, protocol.CallMetadata{IdempotencyKey: "fork-before-relocation"})
	})
	select {
	case <-captured:
	case result := <-forked:
		t.Fatalf("fork settled before reading its parent snapshot: %+v, %v", result.Value, result.Failure)
	case <-ctx.Done():
		t.Fatalf("fork did not reach its parent snapshot: %v", ctx.Err())
	}
	r.must(delivery.SessionsUpdate, protocol.UpdateSessionRequest{
		SessionID: parent.ID, Version: parent.Version, WorkspaceID: protocol.Set(testWorkspaceID(t, r.api, task.Source.Path)),
	}, "relocate-fork-parent")
	r.must(delivery.TaskWorktreesRelease, protocol.TaskWorktreeRequest{ID: task.ID}, "release-fork-workspace")
	close(resume)
	select {
	case result := <-forked:
		if !errors.Is(result.Failure, protocol.ErrRevisionConflict) {
			t.Fatalf("fork from the old workspace = %+v, %v; want revision conflict", result.Value, result.Failure)
		}
	case <-ctx.Done():
		t.Fatalf("fork did not verify the committed parent workspace: %v", ctx.Err())
	}
	child := r.must(forkMethod, input, "fork-after-relocation").(*protocol.Session)
	if child.WorkspaceID != testWorkspaceID(t, r.api, task.Source.Path) {
		t.Fatalf("fork after relocation bound to %+v; want %+v", child.WorkspaceID, task.Source)
	}
}

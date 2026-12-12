package bootstrap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestInterruptedHandoffReadDoesNotInvalidateTheWorktree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "original")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-preview-task").(*protocol.TaskWorktree)
	request := protocol.TaskWorktreeRequest{ID: task.ID}
	before := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.WorktreeHandoff)

	entered, proceed := armGit(beforeHandoffPreview)
	ctx, cancel := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	result := make(chan protocol.OperationResult, 1)
	var caller sync.WaitGroup
	defer func() {
		cancel()
		if err := os.WriteFile(proceed, nil, 0o600); err != nil {
			t.Error(err)
		}
		caller.Wait()
	}()
	caller.Go(func() {
		result <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesPreview, request, protocol.CallMetadata{})
	})
	awaitTaskGitBoundary(t, ctx, entered, result)
	cancel()
	failure := (<-result).Failure
	if !errors.Is(failure, context.Canceled) || errors.Is(failure, protocol.ErrRevisionConflict) || errors.Is(failure, protocol.ErrWorkspaceUnavailable) {
		t.Fatalf("interrupted read classified as %v", failure)
	}
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	after := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.WorktreeHandoff)
	if after.Digest != before.Digest {
		t.Fatalf("handoff changed from %s to %s", before.Digest, after.Digest)
	}
}

func TestTaskWorktreeHandoffBindsTheDestinationAtWriteTime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	for _, boundary := range []taskGitBoundary{beforeHandoffLock, beforeHandoffApply} {
		t.Run(string(boundary), func(t *testing.T) { testHandoffWhileSwitchingBranch(t, boundary) })
	}
}

func testHandoffWhileSwitchingBranch(t *testing.T, boundary taskGitBoundary) {
	t.Helper()
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	git("branch", "replacement")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "HEAD",
	}, "create-handoff-task").(*protocol.TaskWorktree)
	const file, contents = "handed-off.txt", "approved staged change"
	if err := os.WriteFile(filepath.Join(task.Workspace.Path, file), []byte(contents+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskWorktreeRequest{ID: task.ID}, "").(*protocol.WorktreeHandoff)

	entered, proceed := armGit(boundary)
	ctx, cancel := context.WithTimeout(protocolLifecycleContext(t.Context()), lifecycleWaitBudget(t))
	var caller sync.WaitGroup
	defer func() {
		cancel()
		if err := os.WriteFile(proceed, nil, 0o600); err != nil {
			t.Error(err)
		}
		caller.Wait()
	}()
	request := protocol.ApplyWorktreeHandoffRequest{ID: task.ID, Digest: preview.Digest}
	options := protocol.CallMetadata{IdempotencyKey: "apply-approved-handoff"}
	result := make(chan protocol.OperationResult, 1)
	caller.Go(func() { result <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesApply, request, options) })
	awaitTaskGitBoundary(t, ctx, entered, result)
	switchBranch := exec.CommandContext(ctx, realGit, "-C", source, "switch", "--quiet", "replacement")
	output, switchErr := switchBranch.CombinedOutput()
	if boundary == beforeHandoffLock && switchErr != nil {
		t.Fatalf("switch before lock: %v: %s", switchErr, output)
	}
	if boundary == beforeHandoffApply && switchErr == nil {
		t.Errorf("Git switched the destination branch while the approved handoff was writing: %s", output)
	}
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	caller.Wait()
	applied := <-result
	if boundary == beforeHandoffLock {
		for _, attempt := range []protocol.OperationResult{
			applied, r.Endpoint().Invoke(ctx, delivery.TaskWorktreesApply, request, options),
		} {
			if !errors.Is(attempt.Failure, protocol.ErrRevisionConflict) || !attempt.Failure.RPCData().RecordedOutcome {
				t.Errorf("handoff to a replaced branch = %+v, %v; want recorded revision conflict", attempt.Value, attempt.Failure)
			}
		}
		if status := git("status", "--porcelain"); status != "" {
			t.Errorf("refused handoff changed the destination: %s", status)
		}
		return
	}
	if applied.Failure != nil {
		t.Fatalf("approved handoff failed: %v", applied.Failure)
	}
	if branch := git("branch", "--show-current"); branch != "target" {
		t.Errorf("handoff was applied to branch %q; want target", branch)
	}
	if staged := git("show", ":"+file); staged != contents {
		t.Errorf("staged contents = %q; want %q", staged, contents)
	}
}

func TestTaskWorktreeHandoffTargetsTheOriginalCheckoutHead(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: protocol.WorkspaceRef{Path: source}, Base: "target",
	}, "detached-handoff-parent").(*protocol.TaskWorktree)
	child := r.must(delivery.TaskWorktreesCreate, protocol.CreateTaskWorktreeRequest{
		Source: parent.Workspace, Base: "HEAD",
	}, "detached-handoff-child").(*protocol.TaskWorktree)
	const file, contents = "handed-off.txt", "handed off in the selected checkout"
	if err := os.WriteFile(filepath.Join(child.Workspace.Path, file), []byte(contents+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := protocol.TaskWorktreeRequest{ID: child.ID}
	detached := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.WorktreeHandoff)
	if detached.Head != parent.Base || detached.Branch != nil || detached.Worktree.Source != parent.Workspace {
		t.Fatalf("detached handoff targets %+v; want checkout %s at %s", detached, parent.Workspace.Path, parent.Base)
	}
	apply := protocol.ApplyWorktreeHandoffRequest{ID: child.ID, Digest: detached.Digest}
	const branch = "handoff-target"
	git("-C", parent.Workspace.Path, "switch", "--quiet", "-c", branch)
	attached := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.WorktreeHandoff)
	if attached.Head != detached.Head || attached.Branch == nil || *attached.Branch != branch || attached.Digest == detached.Digest {
		t.Fatalf("branch change at the same commit did not change the handoff: %+v; old = %+v", attached, detached)
	}
	refused := r.Endpoint().Invoke(protocolLifecycleContext(t.Context()), delivery.TaskWorktreesApply, apply,
		protocol.CallMetadata{IdempotencyKey: "detached-handoff-stale"})
	if !errors.Is(refused.Failure, protocol.ErrRevisionConflict) {
		t.Fatalf("apply after switching branches = %+v, %v", refused.Value, refused.Failure)
	}
	if changed := git("-C", parent.Workspace.Path, "status", "--porcelain"); changed != "" {
		t.Fatalf("refused handoff changed the original checkout: %s", changed)
	}
	git("-C", parent.Workspace.Path, "switch", "--quiet", "--detach")
	r.must(delivery.TaskWorktreesApply, apply, "apply-detached-handoff")
	if got := git("-C", parent.Workspace.Path, "show", ":"+file); got != contents {
		t.Fatalf("staged checkout contents = %q; want %q", got, contents)
	}
	if _, err := os.Stat(filepath.Join(source, file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("handoff changed the primary checkout: %v", err)
	}
}

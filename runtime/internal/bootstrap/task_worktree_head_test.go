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
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), fixtureCommandKey("create-preview-task")).(*protocol.TaskTree)
	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	before := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.Handoff)

	entered, proceed := armGit(beforeHandoffPreview)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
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
		result <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesPreview, request, protocol.CommandOptions{})
	})
	awaitTaskGitBoundary(t, ctx, entered, result)
	cancel()
	failure := (<-result).Failure
	if !errors.Is(failure, context.Canceled) || errors.Is(failure, protocol.ErrWorkspaceChanged) || errors.Is(failure, protocol.ErrWorkspaceUnavailable) {
		t.Fatalf("interrupted read classified as %v", failure)
	}
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	after := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.Handoff)
	if after.Digest != before.Digest {
		t.Fatalf("handoff changed from %s to %s", before.Digest, after.Digest)
	}
}

func TestTaskWorktreeHandoffRequiresACompletedStatusCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git signal fixture uses a POSIX shell")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), fixtureCommandKey("create")).(*protocol.TaskTree)
	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	if err := os.WriteFile(filepath.Join(source, "local.txt"), []byte("local change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	armGit(terminateStatus)
	if preview, err := r.api.query[*protocol.Handoff](t.Context(), delivery.TaskWorktreesPreview, request); err == nil {
		t.Fatalf("a terminated Git process certified a dirty destination as clean: %+v", preview)
	}
	armGit("")
	r.mustFail(delivery.TaskWorktreesPreview, request, "", protocol.ErrWorkspaceChanged)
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
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), fixtureCommandKey("create-handoff-task")).(*protocol.TaskTree)
	const file, contents = "handed-off.txt", "approved staged change"
	if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, file), []byte(contents+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)

	entered, proceed := armGit(boundary)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	var caller sync.WaitGroup
	defer func() {
		cancel()
		if err := os.WriteFile(proceed, nil, 0o600); err != nil {
			t.Error(err)
		}
		caller.Wait()
	}()
	request := protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest}
	options := protocol.CommandOptions{IdempotencyKey: "apply-approved-handoff"}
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
			if !errors.Is(attempt.Failure, protocol.ErrWorkspaceChanged) || !attempt.Failure.Recorded() {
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

func TestTaskWorktreeHandoffProtectsAnIndexChangeReversedOnDisk(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), fixtureCommandKey("create")).(*protocol.TaskTree)
	checkout := testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath
	if err := os.WriteFile(filepath.Join(checkout, "task.txt"), []byte("from the task\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	preview := r.must(delivery.TaskWorktreesPreview, key, "").(*protocol.Handoff)

	draft := filepath.Join(source, "draft.txt")
	if err := os.WriteFile(draft, []byte("staged draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "draft.txt")
	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	refused := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesPreview, key, protocol.CommandOptions{})
	if !errors.Is(refused.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("preview over a staged draft = %+v", refused)
	}
	apply := protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest}
	refused = r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesApply, apply, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("preserve-staged-draft")})
	if !errors.Is(refused.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("handoff over a staged draft = %+v", refused)
	}
	if status := git("status", "--porcelain"); status != "AD draft.txt" || git("show", ":draft.txt") != "staged draft" {
		t.Fatalf("handoff changed the destination: %q", status)
	}
}

func TestTaskWorktreeHandoffTargetsTheOriginalCheckoutHead(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), "detached-handoff-parent").(*protocol.TaskTree)
	child := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, parent.WorkspaceID, "HEAD", ""), "detached-handoff-child").(*protocol.TaskTree)
	const file, contents = "handed-off.txt", "handed off in the selected checkout"
	if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath, file), []byte(contents+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := protocol.TaskKey{TaskID: child.ID, Version: child.Version}
	detached := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.Handoff)
	if detached.Target.Head != parent.BaseCommit || detached.Target.Branch != "" || detached.Task.SourceID != parent.WorkspaceID {
		t.Fatalf("detached handoff targets %+v; want checkout %s at %s", detached, testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath, parent.BaseCommit)
	}
	apply := protocol.HandoffRequest{Preview: detached.Preview, Digest: detached.Digest}
	const branch = "handoff-target"
	git("-C", testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath, "switch", "--quiet", "-c", branch)
	attached := r.must(delivery.TaskWorktreesPreview, request, "").(*protocol.Handoff)
	if attached.Target.Head != detached.Target.Head || attached.Target.Branch != branch || attached.Digest == detached.Digest {
		t.Fatalf("branch change at the same commit did not change the handoff: %+v; old = %+v", attached, detached)
	}
	refused := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesApply, apply,
		protocol.CommandOptions{IdempotencyKey: "detached-handoff-stale"})
	if !errors.Is(refused.Failure, protocol.ErrWorkspaceChanged) {
		t.Fatalf("apply after switching branches = %+v, %v", refused.Value, refused.Failure)
	}
	if changed := git("-C", testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath, "status", "--porcelain"); changed != "" {
		t.Fatalf("refused handoff changed the original checkout: %s", changed)
	}
	git("-C", testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath, "switch", "--quiet", "--detach")
	r.must(delivery.TaskWorktreesApply, apply, "apply-detached-handoff")
	if got := git("-C", testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath, "show", ":"+file); got != contents {
		t.Fatalf("staged checkout contents = %q; want %q", got, contents)
	}
	if _, err := os.Stat(filepath.Join(source, file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("handoff changed the primary checkout: %v", err)
	}
}

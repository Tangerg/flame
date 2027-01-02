package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type taskGitBoundary string

const (
	beforeBaseResolution           taskGitBoundary = "before-resolve-base"
	beforeCheckoutRegistration     taskGitBoundary = "before-register"
	afterCheckoutRegistration      taskGitBoundary = "after-register"
	beforeHandoffPreview           taskGitBoundary = "before-preview"
	terminateStatus                taskGitBoundary = "kill-status"
	beforeHandoffLock              taskGitBoundary = "before-handoff-lock"
	beforeHandoffApply             taskGitBoundary = "before-apply"
	afterHandoffApply              taskGitBoundary = "after-apply"
	beforeUntrackedInclusion       taskGitBoundary = "before-untracked-inclusion"
	beforeCheckoutReleasePreflight taskGitBoundary = "before-release-preflight"
	afterCheckoutRemoval           taskGitBoundary = "after-remove"
)

func settledTask(t *testing.T, r *poMCPRuntime, method delivery.Name, key string, initial protocol.OperationResult) *protocol.TaskTree {
	t.Helper()
	if initial.Receipt == nil || initial.Receipt.Key != key || initial.Receipt.Method != method.String() {
		t.Fatalf("missing task admission after handoff: %+v", initial)
	}
	if initial.Failure != nil && !errors.Is(initial.Failure, protocol.ErrCommandProcessing) {
		t.Fatalf("task after handoff: %v", initial.Failure)
	}
	evidence := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: key, WaitMs: protocol.MaxCommandWaitMs}, "").(*protocol.CommandLookup)
	result, err := evidence.Result[protocol.TaskTree](initial.Receipt.Scope, method.String(), key)
	if err != nil || evidence.Receipt.RequestID != initial.Receipt.RequestID || !evidence.Receipt.DecidedAt.Equal(initial.Receipt.DecidedAt) {
		t.Fatalf("settlement changed the original task admission: %+v, %+v, %v", initial, evidence, err)
	}
	if initial.Failure == nil && !reflect.DeepEqual(result, initial.Value) {
		t.Fatalf("lookup changed task result: %+v, want %+v", result, initial.Value)
	}
	return result
}

func TestTaskWorktreeReceiptsSurviveRequestCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	for _, boundary := range []taskGitBoundary{beforeHandoffPreview, afterHandoffApply, beforeCheckoutReleasePreflight, afterCheckoutRemoval} {
		t.Run(string(boundary), func(t *testing.T) {
			source, git := taskWorktreeTestRepository(t)
			const name = "material.txt"
			const original, proposed = "original\n", "handed off \n"
			if err := os.WriteFile(filepath.Join(source, name), []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			git("add", name)
			git("commit", "--quiet", "-m", "initial checkout")
			git("config", "apply.whitespace", "fix")
			requireStaged := func(want string) {
				t.Helper()
				body, err := exec.CommandContext(t.Context(), "git", "-C", source, "show", ":"+name).CombinedOutput()
				if err != nil || string(body) != want {
					t.Fatalf("staged material = %q, %v; want %q", body, err, want)
				}
			}
			cfg := testRuntimeConfig(t)
			cfg.defaultWorkspacePath = source
			armGit := prepareTaskGitBoundary(t, &cfg)
			r := poMCPOpen(t, cfg)
			task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", ""), fixtureCommandKey("receipt-task")).(*protocol.TaskTree)

			var method delivery.Name
			var request any
			var preview *protocol.Handoff
			releasing := boundary == beforeCheckoutReleasePreflight || boundary == afterCheckoutRemoval
			if releasing {
				method, request = delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: task.ID, Version: task.Version}
			} else {
				if err := os.WriteFile(filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, name), []byte(proposed), 0o600); err != nil {
					t.Fatal(err)
				}
				preview = r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)
				method, request = delivery.TaskWorktreesApply, protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest}
			}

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
			first := make(chan protocol.OperationResult, 1)
			options := protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("cancelled-git-command")}
			caller.Go(func() { first <- r.Endpoint().Invoke(ctx, method, request, options) })
			awaitTaskGitBoundary(t, ctx, entered, first)
			if boundary == afterCheckoutRemoval {
				if _, err := os.Stat(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("Git had not removed the checkout at cancellation: %v", err)
				}
			} else if boundary == afterHandoffApply {
				requireStaged(proposed)
			}
			cancel()
			if err := os.WriteFile(proceed, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			caller.Wait()
			initial := <-first
			switch boundary {
			case beforeHandoffPreview:
				requireStaged(original)
			case beforeCheckoutReleasePreflight:
				if _, err := os.Stat(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath); err != nil {
					t.Fatalf("release changed the checkout during cancelled preflight: %v", err)
				}
			}
			var settled *protocol.TaskTree
			if boundary == beforeHandoffPreview || boundary == beforeCheckoutReleasePreflight {
				if initial.Failure == nil {
					t.Fatalf("cancelled preflight returned a success: %+v", initial.Value)
				}
			} else {
				settled = settledTask(t, r, method, options.IdempotencyKey, initial)
			}

			r = reopenPluginRuntime(t, r, &cfg)

			retry, stop := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
			defer stop()
			result := r.Endpoint().Invoke(retry, method, request, options)
			if result.Failure != nil {
				t.Fatalf("retry with the original key after %s = %v", boundary, result.Failure)
			}
			if settled != nil && !reflect.DeepEqual(result.Value, settled) {
				t.Fatalf("restart changed the accepted receipt: %+v; want %+v", result.Value, settled)
			}
			if releasing {
				tasks := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
				if len(tasks.Data) != 0 {
					t.Fatalf("release receipt left registered worktrees: %+v", tasks.Data)
				}
				return
			}
			handoff := result.Value.(*protocol.TaskTree)
			if handoff.ID != preview.Task.ID || handoff.Version == preview.Task.Version || handoff.State != protocol.TreeReady {
				t.Fatalf("retry returned a different handoff: %+v, want %+v", handoff, preview)
			}
			requireStaged(proposed)
			if changed := git("diff", "--name-only"); changed != "" {
				t.Fatalf("handoff left unstaged material: %q", changed)
			}
		})
	}
}

func TestTaskWorktreeCreationSettlesAcrossRequestCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	for _, boundary := range []taskGitBoundary{beforeBaseResolution, afterCheckoutRegistration} {
		t.Run(string(boundary), func(t *testing.T) {
			source, git := taskWorktreeTestRepository(t)
			git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
			cfg := testRuntimeConfig(t)
			cfg.defaultWorkspacePath = source
			armGit := prepareTaskGitBoundary(t, &cfg)
			r := poMCPOpen(t, cfg)
			registered := func() []string {
				var paths []string
				for line := range strings.SplitSeq(git("worktree", "list", "--porcelain"), "\n") {
					if path, ok := strings.CutPrefix(line, "worktree "); ok {
						paths = append(paths, path)
					}
				}
				return paths
			}
			request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", "")
			options := protocol.CommandOptions{IdempotencyKey: "cancelled-worktree-creation"}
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
			first := make(chan protocol.OperationResult, 1)
			caller.Go(func() { first <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesCreate, request, options) })
			awaitTaskGitBoundary(t, ctx, entered, first)
			paths := registered()
			expectedRegistrations := 1
			if boundary == afterCheckoutRegistration {
				expectedRegistrations = 2
			}
			if len(paths) != expectedRegistrations {
				t.Fatalf("Git registrations at %s = %q", boundary, paths)
			}
			cancel()
			if err := os.WriteFile(proceed, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			caller.Wait()
			initial := <-first
			var settled *protocol.TaskTree
			if boundary == beforeBaseResolution {
				if paths := registered(); initial.Failure == nil || len(paths) != 1 {
					t.Fatalf("cancelled preflight = %+v, %v; Git registrations = %q", initial.Value, initial.Failure, paths)
				}
			} else {
				settled = settledTask(t, r, delivery.TaskWorktreesCreate, options.IdempotencyKey, initial)
			}

			r = reopenPluginRuntime(t, r, &cfg)
			retry, stop := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
			defer stop()
			result := r.Endpoint().Invoke(retry, delivery.TaskWorktreesCreate, request, options)
			if result.Failure != nil {
				t.Fatalf("retry with the original creation key after %s = %v", boundary, result.Failure)
			}
			task := result.Value.(*protocol.TaskTree)
			published := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
			if paths := registered(); !task.Available || len(paths) != 2 || paths[1] != testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath ||
				len(published.Data) != 1 || !reflect.DeepEqual(published.Data[0], *task) {
				t.Fatalf("creation receipt = %+v; registrations = %q; catalog = %+v", task, paths, published.Data)
			}
			if boundary == afterCheckoutRegistration && (paths[1] != testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath || !reflect.DeepEqual(settled, result.Value)) {
				t.Fatalf("restart changed the registered checkout: before = %+v (%q), after = %+v", settled, paths[1], task)
			}
		})
	}
}

func TestTaskWorktreeCreationSurvivesSourceRelease(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git timing fixture uses a POSIX shell")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "task source base")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	armGit := prepareTaskGitBoundary(t, &cfg)
	r := poMCPOpen(t, cfg)
	parent := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-parent-before-release").(*protocol.TaskTree)
	git("commit", "--quiet", "--allow-empty", "-m", "advance the primary checkout")

	entered, proceed := armGit(beforeCheckoutRegistration)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	var caller sync.WaitGroup
	defer func() {
		cancel()
		if err := os.WriteFile(proceed, nil, 0o600); err != nil {
			t.Error(err)
		}
		caller.Wait()
	}()
	request := taskCreation(t, r, parent.WorkspaceID, "HEAD", "")
	options := protocol.CommandOptions{IdempotencyKey: "create-child-from-captured-head"}
	first := make(chan protocol.OperationResult, 1)
	caller.Go(func() { first <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesCreate, request, options) })
	awaitTaskGitBoundary(t, ctx, entered, first)

	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: parent.ID, Version: parent.Version}, "release-parent-during-creation")
	if _, err := os.Stat(testWorkspace(t, r.api, parent.WorkspaceID).Root.HostPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source checkout survived its release: %v", err)
	}
	if err := os.WriteFile(proceed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	caller.Wait()
	initial := <-first
	if initial.Failure != nil {
		t.Fatalf("accepted child registration failed after releasing its source: %v", initial.Failure)
	}
	child := initial.Value.(*protocol.TaskTree)
	if !child.Available || child.SourceID != parent.WorkspaceID ||
		child.BaseCommit != parent.BaseCommit || git("-C", testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath, "rev-parse", "HEAD") != parent.BaseCommit {
		t.Fatalf("child registration lost its captured source and commit: %+v; parent = %+v", child, parent)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	replayed := r.Endpoint().Invoke(t.Context(), delivery.TaskWorktreesCreate, request, options)
	if replayed.Failure != nil || !reflect.DeepEqual(replayed.Value, initial.Value) {
		t.Fatalf("replay after source release = %+v, %v; want %+v", replayed.Value, replayed.Failure, initial.Value)
	}
	if registrations := git("worktree", "list", "--porcelain"); strings.Count(registrations, "worktree ") != 2 ||
		!strings.Contains(registrations, "worktree "+testWorkspace(t, r.api, child.WorkspaceID).Root.HostPath+"\n") {
		t.Fatalf("the original command did not leave exactly one child registration: %s", registrations)
	}
}

func prepareTaskGitBoundary(t *testing.T, cfg *assemblyConfig) func(taskGitBoundary) (string, string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	control := t.TempDir()
	entered, proceed, armed := filepath.Join(control, "entered"), filepath.Join(control, "proceed"), filepath.Join(control, "boundary")
	const wrapper = `
boundary=
if [ -f "$control/boundary" ]; then boundary=$(cat "$control/boundary"); fi
operation=
previous=
for argument do
  case "$argument" in
    list) if [ "$previous" = worktree ]; then operation=preview; fi ;;
    apply) operation=apply ;;
    status) operation=status ;;
    update-ref) operation=handoff-lock ;;
    --intent-to-add) if [ "$previous" = add ]; then operation=untracked-inclusion; fi ;;
    *'^{commit}') operation=resolve-base ;;
    add) if [ "$previous" = worktree ]; then operation=register; fi ;;
    --absolute-git-dir) operation=release-preflight ;;
    remove) if [ "$previous" = worktree ]; then operation=remove; fi ;;
  esac
  previous=$argument
done
if [ -z "$boundary" ] || [ "$operation" != "${boundary#*-}" ]; then
  exec "$git" "$@"
fi
case "$boundary" in
kill-status) kill -KILL "$$" ;;
after-*)
  "$git" "$@" || exit
  ;;
esac
: > "$control/entered" || exit
while [ ! -f "$control/proceed" ]; do sleep 0.02 || exit; done
case "$boundary" in
before-*)
  exec "$git" "$@"
  ;;
esac
`
	executable := filepath.Join(control, "git")
	script := fmt.Sprintf("#!/bin/sh\ngit='%s'\ncontrol='%s'\n%s", realGit, control, wrapper)
	if err := os.WriteFile(executable, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg.distribution.WorkspaceGit.Executable = executable
	return func(boundary taskGitBoundary) (string, string) {
		if err := os.WriteFile(armed, []byte(boundary), 0o600); err != nil {
			t.Fatal(err)
		}
		return entered, proceed
	}
}

func awaitTaskGitBoundary(t *testing.T, ctx context.Context, entered string, result <-chan protocol.OperationResult) {
	t.Helper()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		_, err := os.Stat(entered)
		if err == nil {
			return
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		select {
		case returned := <-result:
			t.Fatalf("command settled before the Git boundary: %+v, %v", returned.Value, returned.Failure)
		case <-ctx.Done():
			t.Fatalf("command did not reach the Git boundary: %v", ctx.Err())
		case <-poll.C:
		}
	}
}

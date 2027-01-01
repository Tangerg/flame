package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

func TestTaskWorktreeCatalogExcludesRefusedGitRegistrations(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	const file = "material.txt"
	const material = "material in the original checkout\n"
	const filter = "checkout-fixture"
	if err := os.WriteFile(filepath.Join(source, file), []byte(material), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, ".gitattributes"), []byte(file+" filter="+filter+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", file, ".gitattributes")
	git("commit", "--quiet", "-m", "material with a checkout filter")
	section := "filter." + filter
	git("config", section+".smudge", "false")
	git("config", section+".required", "true")
	before := git("worktree", "list", "--porcelain")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	ctx := t.Context()
	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", "")
	options := protocol.CommandOptions{IdempotencyKey: "task-refused-by-checkout-filter"}
	refused := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesCreate, request, options)
	if !errors.Is(refused.Failure, protocol.ErrVcsUnavailable) || !refused.Failure.Recorded() {
		t.Errorf("native checkout refusal = %+v, %v; want a recorded Git failure", refused.Value, refused.Failure)
	}
	if after := git("worktree", "list", "--porcelain"); after != before {
		t.Fatalf("failed checkout left a Git registration: %s", after)
	}
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 0 {
		t.Errorf("catalog published a task Git refused to register: %+v", catalog.Data)
	}

	git("config", "--remove-section", section)
	replayed := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesCreate, request, options)
	if replayed.Failure == nil || refused.Failure == nil || !reflect.DeepEqual(replayed.Failure.Problem(), refused.Failure.Problem()) {
		t.Errorf("original key after repairing the filter = %+v, %v; want the original refusal", replayed.Value, replayed.Failure)
	}
	created := r.must(delivery.TaskWorktreesCreate, request, "task-after-checkout-filter-repair").(*protocol.TaskTree)
	catalog = r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 1 || !reflect.DeepEqual(catalog.Data[0], *created) {
		t.Fatalf("catalog after successful registration = %+v; want only %+v", catalog.Data, created)
	}
}

func TestTaskWorktreeCatalogPersistsEscapedSetupOutput(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("workspace setup requires the native sandbox")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	const outputBytes = 3000
	command := fmt.Sprintf(`i=0; while [ "$i" -lt %d ]; do printf '\001'; i=$((i + 1)); done`, outputBytes)
	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", command)
	const key = "task-with-escaped-setup"
	created := r.must(delivery.TaskWorktreesCreate, request, key).(*protocol.TaskTree)
	if created.Setup == nil {
		t.Fatal("the creation receipt omitted setup")
	}
	if created.Setup.ExitCode == nil || *created.Setup.ExitCode != 0 || !strings.HasPrefix(created.Setup.Output[0].Text, strings.Repeat("\x01", outputBytes)) {
		prefix := created.Setup.Output[0].Text[:min(80, len(created.Setup.Output[0].Text))]
		t.Fatalf("native setup returned %d bytes starting with %q; want %d control bytes", len(created.Setup.Output[0].Text), prefix, outputBytes)
	}

	r = reopenPluginRuntime(t, r, &cfg)
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Data) != 1 || !reflect.DeepEqual(catalog.Data[0], *created) {
		t.Fatal("cold catalog did not preserve the original setup result")
	}
	replayed := r.must(delivery.TaskWorktreesCreate, request, key).(*protocol.TaskTree)
	if !reflect.DeepEqual(replayed, created) {
		t.Fatal("cold replay changed the original setup result")
	}
	r.must(delivery.TaskWorktreesRelease, protocol.TaskKey{TaskID: created.ID, Version: created.Version}, "release-task-with-escaped-setup")
}

func TestTaskWorktreeCatalogReportsOnlyCommittedChanges(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial checkout")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	ctx, cancel := context.WithTimeout(t.Context(), lifecycleWaitBudget(t))
	defer cancel()
	_, changes, err := r.api.subscribe[*protocol.CatalogStart, protocol.CatalogEvent](ctx, "runtime.watch", protocol.WatchRuntimeRequest{
		Topics: []protocol.Topic{{Name: protocol.TopicTasks}, {Name: protocol.TopicSessions}},
	})
	if err != nil {
		t.Fatal(err)
	}
	next, stop := iter.Pull2(changes)
	defer stop()
	expect := func(want protocol.TopicName) protocol.CatalogEvent {
		t.Helper()
		event, err, ok := next()
		if !ok || err != nil || event.Invalidate == nil || event.Invalidate.Topic.Name != want {
			t.Fatalf("next notification = %+v, %v, observed=%t; want %s", event, err, ok, want)
		}
		return event
	}
	expectSessionBarrier := func(key string) {
		t.Helper()
		session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: key}}, key).(*protocol.SessionInfo)
		event := expect(protocol.TopicSessions)
		if event.SessionID() != session.ID {
			t.Fatalf("the catalog watch identified session %q, want %q", event.SessionID(), session.ID)
		}
		if event.Invalidate.Ref == nil || *event.Invalidate.Ref != (protocol.Ref{Type: "Session", ID: session.ID}) {
			t.Fatalf("session notification = %+v; want %s", event, session.ID)
		}
	}

	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, testWorkspaceID(t, r.api, source), "HEAD", ""), "create-observed-worktree").(*protocol.TaskTree)
	expect(protocol.TopicTasks)
	draft := filepath.Join(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "draft.txt")
	if err := os.WriteFile(draft, []byte("unfinished work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	request := protocol.TaskKey{TaskID: task.ID, Version: task.Version}
	refusal := r.Endpoint().Invoke(ctx, delivery.TaskWorktreesRelease, request, protocol.CommandOptions{
		IdempotencyKey: "release-dirty-observed-worktree",
	})
	if !errors.Is(refusal.Failure, protocol.ErrTaskInUse) {
		t.Fatalf("dirty release = %+v, %v; want revision conflict", refusal.Value, refusal.Failure)
	}
	expectSessionBarrier("after-refused-worktree-release")

	if err := os.Remove(draft); err != nil {
		t.Fatal(err)
	}
	const key = "release-clean-observed-worktree"
	r.must(delivery.TaskWorktreesRelease, request, key)
	expect(protocol.TopicTasks)
	r.must(delivery.TaskWorktreesRelease, request, key)
	expectSessionBarrier("after-replayed-worktree-release")
}

func TestTaskCatalogKeepsTheOriginalDefaultCheckoutAfterRestart(t *testing.T) {
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "base")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)
	selected := r.must(delivery.WorkspacesResolve, protocol.ResolveWorkspaceRequest{Locator: protocol.Locator{Kind: protocol.LocatorDefault}}, "").(*protocol.Workspace)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, selected.ID, "HEAD", ""), fixtureCommandKey("task-from-default")).(*protocol.TaskTree)
	cfg.defaultWorkspacePath = t.TempDir()
	r = reopenPluginRuntime(t, r, &cfg)
	defer r.close()
	catalog := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(catalog.Sources) != 1 || catalog.Sources[0].ID != task.SourceID || catalog.Sources[0].Root.HostPath != selected.Root.HostPath {
		t.Fatalf("task lost its original source after the default moved: %+v", catalog)
	}
}

package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/sandbox"
)

type heldTaskSetup struct {
	request     protocol.CreateTaskRequest
	key         string
	ctx         context.Context
	cancel      context.CancelFunc
	result      chan protocol.OperationResult
	releasePath string
	requests    sync.WaitGroup
}

func holdTaskSetup(t *testing.T, r *poMCPRuntime, request protocol.CreateTaskRequest, existing *protocol.TaskTree, key string) *heldTaskSetup {
	t.Helper()
	const releaseFile = "release-setup"
	parent := filepath.Dir(testWorkspace(t, r.api, existing.WorkspaceID).Root.HostPath)
	request.Setup = "mkfifo " + releaseFile + " && read -r release < " + releaseFile
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	setup := &heldTaskSetup{request: request, key: key, ctx: ctx, cancel: cancel, result: make(chan protocol.OperationResult, 1)}
	t.Cleanup(func() {
		setup.cancel()
		setup.requests.Wait()
	})
	setup.requests.Go(func() {
		setup.result <- r.Endpoint().Invoke(ctx, delivery.TaskWorktreesCreate, request, protocol.CommandOptions{IdempotencyKey: key})
	})

	ready, cancelReady := context.WithTimeout(ctx, 20*time.Second)
	defer cancelReady()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		// Only setup creates this pipe. Listing Git worktrees can race a partial registration.
		entries, err := os.ReadDir(parent)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			path := filepath.Join(parent, entry.Name(), releaseFile)
			if _, err := os.Stat(path); err == nil {
				setup.releasePath = path
				return setup
			} else if !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		}
		select {
		case reply := <-setup.result:
			t.Fatalf("setup settled before it reached the fixture gate: %v", reply.Failure)
		case <-ready.Done():
			t.Fatal("the new checkout never started its setup")
		case <-poll.C:
		}
	}
}

func TestTaskWorktreeSetupKeepsOtherTasksAvailable(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("workspace setup requires the native sandbox")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial snapshot")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)

	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", "")
	existing := r.must(delivery.TaskWorktreesCreate, request, fixtureCommandKey("existing-task")).(*protocol.TaskTree)

	setup := holdTaskSetup(t, r, request, existing, fixtureCommandKey("task-with-held-setup"))

	listCtx, cancelList := context.WithTimeout(setup.ctx, 5*time.Second)
	defer cancelList()
	listed := make(chan protocol.OperationResult, 1)
	setup.requests.Go(func() {
		listed <- r.Endpoint().Invoke(listCtx, delivery.TaskWorktreesList, protocol.ListTasksRequest{}, protocol.CommandOptions{})
	})
	select {
	case result := <-listed:
		if result.Failure != nil {
			t.Fatalf("the existing task catalog failed during setup: %v", result.Failure)
		}
		list := result.Value.(*protocol.TreeCatalog)
		if len(list.Data) != 2 || !slices.ContainsFunc(list.Data, func(task protocol.TaskTree) bool { return task.ID == existing.ID && task.Available }) || !slices.ContainsFunc(list.Data, func(task protocol.TaskTree) bool { return task.State == protocol.TreePreparing && !task.Available }) {
			t.Fatalf("catalog failed to distinguish the preparing tree from the available one: %+v", list.Data)
		}
	case <-listCtx.Done():
		t.Fatal("one checkout's unfinished setup blocked the task catalog")
	}

	parallel := r.Endpoint().Invoke(setup.ctx, delivery.TaskWorktreesCreate, request, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("parallel-task")})
	if parallel.Failure != nil {
		t.Fatalf("the same repository could not create another task while setup was running: %v", parallel.Failure)
	}
	parallelTask := parallel.Value.(*protocol.TaskTree)
	if !parallelTask.Available || testWorkspace(t, r.api, parallelTask.WorkspaceID).Root.HostPath == testWorkspace(t, r.api, existing.WorkspaceID).Root.HostPath ||
		testWorkspace(t, r.api, parallelTask.WorkspaceID).Root.HostPath == filepath.Dir(setup.releasePath) || parallelTask.BaseCommit != existing.BaseCommit {
		t.Fatalf("parallel creation did not produce an independent checkout at the chosen commit: %+v", parallelTask)
	}
	if status := git("status", "--porcelain"); status != "" {
		t.Fatalf("task preparation changed the source checkout: %q", status)
	}

	pipe, err := os.OpenFile(setup.releasePath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pipe.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := pipe.WriteString("continue\n"); err != nil {
		t.Fatal(err)
	}
	result := <-setup.result
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	finished := result.Value.(*protocol.TaskTree)
	if !finished.Available || finished.Setup == nil || finished.Setup.ExitCode == nil || *finished.Setup.ExitCode != 0 {
		t.Fatalf("the finished checkout was not published with its setup outcome: %+v", finished)
	}
	list := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(list.Data) != 3 || !slices.ContainsFunc(list.Data, func(task protocol.TaskTree) bool {
		return task.ID == finished.ID && task.Available && task.Setup != nil && task.Setup.ExitCode != nil && *task.Setup.ExitCode == 0
	}) {
		t.Fatalf("the finished checkout was missing from the catalog: %+v", list.Data)
	}
}

func TestTaskWorktreeCreateRecoversReceiptAfterSetupCancellation(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("workspace setup requires the native sandbox")
	}
	source, git := taskWorktreeTestRepository(t)
	git("commit", "--quiet", "--allow-empty", "-m", "initial snapshot")
	cfg := testRuntimeConfig(t)
	cfg.defaultWorkspacePath = source
	r := poMCPOpen(t, cfg)

	request := taskCreation(t, r, testWorkspaceID(t, r.api, source), "target", "")
	existing := r.must(delivery.TaskWorktreesCreate, request, fixtureCommandKey("existing-task")).(*protocol.TaskTree)
	setup := holdTaskSetup(t, r, request, existing, "task-with-canceled-setup")
	setup.cancel()
	result := <-setup.result
	if !errors.Is(result.Failure, protocol.ErrCommandProcessing) || result.Receipt == nil || result.Receipt.Key != setup.key {
		t.Fatalf("ending observation lost the admitted setup: %+v", result)
	}
	lookup := r.must(delivery.CommandsGet, protocol.GetCommandRequest{Key: setup.key}, "").(*protocol.CommandLookup)
	if lookup.State != protocol.LookupAccepted || lookup.Outcome != protocol.DecisionPending {
		t.Fatalf("observer cancellation stopped an admitted writer: %+v", lookup)
	}

	// Runtime shutdown, unlike cancellation of one observer, interrupts setup.
	r = reopenPluginRuntime(t, r, &cfg)

	list := r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(list.Data) != 2 {
		t.Fatalf("canceled observation lost or duplicated the checkout: %+v", list.Data)
	}
	var published protocol.TaskTree
	for _, task := range list.Data {
		if task.ID != existing.ID {
			published = task
		}
	}
	if !published.Available || published.Setup == nil || published.Setup.ExitCode != nil ||
		testWorkspace(t, r.api, published.WorkspaceID).Root.HostPath != filepath.Dir(setup.releasePath) {
		t.Fatalf("the checkout lacked its actual interrupted setup result: %+v", published)
	}

	replayCtx, cancelReplay := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelReplay()
	replay := r.Endpoint().Invoke(replayCtx, delivery.TaskWorktreesCreate, setup.request, protocol.CommandOptions{IdempotencyKey: setup.key})
	if replay.Failure != nil {
		t.Fatalf("the original command could not recover its published checkout: %v", replay.Failure)
	}
	recovered := replay.Value.(*protocol.TaskTree)
	if recovered.ID != published.ID || recovered.WorkspaceID != published.WorkspaceID ||
		recovered.Setup == nil || recovered.Setup.ExitCode != nil {
		t.Fatalf("the original command returned a different checkout or setup outcome: %+v", recovered)
	}
	list = r.must(delivery.TaskWorktreesList, protocol.ListTasksRequest{}, "").(*protocol.TreeCatalog)
	if len(list.Data) != 2 {
		t.Fatalf("checking the original receipt created another checkout: %+v", list.Data)
	}
}

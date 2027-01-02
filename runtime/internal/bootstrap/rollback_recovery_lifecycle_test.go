package bootstrap

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestFileRollbackRestoresLiteralNamesWithoutCapturingIgnoredFiles(t *testing.T) {
	cfg := testRuntimeConfig(t)
	source, git := taskWorktreeTestRepository(t)
	cfg.defaultWorkspacePath = source
	cfg.checkpointDir = filepath.Join(cfg.stores.DataDirectory, "checkpoints")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(source, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const literal, ignored = "-report [1].txt", "-report 1.txt"
	deleted := "deleted.txt"
	if runtime.GOOS != "windows" {
		deleted = "line\nbreak*.txt"
	}
	write(".gitignore", ignored+"\n")
	write(literal, "original")
	write(deleted, "restore")
	git("add", ".")
	git("commit", "--quiet", "-m", "literal paths")
	write(ignored, "private")
	r := poMCPOpen(t, cfg)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	first := r.runText(session.ID, "original files", fixtureCommandKey("original"))
	r.runText(session.ID, "next turn", fixtureCommandKey("next"))
	write(literal, "changed")
	write(ignored, "keep")
	write("added.txt", "new")
	if err := os.Remove(filepath.Join(source, deleted)); err != nil {
		t.Fatal(err)
	}
	confirmation := reviewRollback(t, r.Endpoint(), session.ID, first, protocol.RollbackHistoryAndFiles)
	if _, err := callSessionRollback(t.Context(), r.Endpoint(), confirmation, fixtureCommandKey("rollback")); err != nil {
		t.Fatal(err)
	}
	if got := git("status", "--porcelain=v1", "--untracked-files=all"); got != "" {
		t.Fatalf("rollback did not restore the original tree: %s", got)
	}
	if data, err := os.ReadFile(filepath.Join(source, ignored)); err != nil || string(data) != "keep" {
		t.Fatalf("ignored file = %q, %v", data, err)
	}
}

// A rollback that cannot be completed ends with its refusal. Its key replays that
// refusal, and the Session can be rolled back again at once.
func TestFileRollbackEndsWithARefusal(t *testing.T) {
	const checkpoint = "checkpoint"
	const originalDraft = "third turn belongs to the original receipt"
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	workspace := t.TempDir()
	if out, err := exec.CommandContext(t.Context(), "git", "-C", workspace, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("initialize disposable workspace: %v: %s", err, out)
	}
	material := filepath.Join(workspace, "material.txt")
	if err := os.WriteFile(material, []byte(checkpoint), 0o600); err != nil {
		t.Fatal(err)
	}
	host, api, stores := openProtocolRuntime(t, newReplyStub("ok"))
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "file rollback receipt",
	}})
	if err != nil {
		t.Fatal(err)
	}
	var runIDs []string
	for _, input := range []string{"first turn", "second turn", originalDraft} {
		started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: input}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, input)
		waitForProtocolRunTerminal(t, ctx, api, started.RunID)
		runIDs = append(runIDs, started.RunID)
	}
	if err := os.WriteFile(material, []byte("workspace edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	endpoint := host.Endpoint()
	request := reviewRollback(t, endpoint, session.ID, runIDs[0], protocol.RollbackHistoryAndFiles)
	if value, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](
		ctx, rollbackCrashMethod, request, protocol.CommandOptions{},
	); value != nil || !errors.Is(err, protocol.ErrInvalidParams) {
		t.Errorf("unkeyed workspace rollback = %+v, %v; want invalid params", value, err)
	}
	if got, err := os.ReadFile(material); err != nil || string(got) != "workspace edit" {
		t.Fatalf("unkeyed rollback changed the working tree: %q, %v", got, err)
	}
	marker := filepath.Join(workspace, ".git")
	moved := filepath.Join(t.TempDir(), "removed-repository")
	if err := os.Rename(marker, moved); err != nil {
		t.Fatal(err)
	}
	files := historyProposal(t, endpoint, session.ID, runIDs[0], protocol.HistoryRollback)
	files.Scope = protocol.RollbackHistoryAndFiles
	preview, err := endpoint.Call[protocol.HistoryProposal, *protocol.HistoryPreview](ctx, "history.preview", files, protocol.CommandOptions{})
	if !errors.Is(err, protocol.ErrBoundaryInvalid) {
		t.Fatalf("review after Git removal returned a preview=%v, error=%v", preview != nil, err)
	}
	if _, err := callSessionRollback(ctx, endpoint, request, fixtureCommandKey("removed-repository")); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("confirmation after Git removal: %v", err)
	}
	if got, err := os.ReadFile(material); err != nil || string(got) != "workspace edit" {
		t.Fatalf("file changed after its repository disappeared: %q, %v", got, err)
	}
	if err := os.Rename(moved, marker); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(material, []byte("later edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := callSessionRollback(ctx, endpoint, request, fixtureCommandKey("workspace-changed")); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("confirmation crossed workspace edit: %v", err)
	}
	if err := os.WriteFile(material, []byte("workspace edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.command[*protocol.Session](ctx, "sessions.update", protocol.UpdateSessionRequest{SessionID: session.ID, Version: info.Version, Title: new("changed after preview")}); err != nil {
		t.Fatal(err)
	}
	if _, err := callSessionRollback(ctx, endpoint, request, fixtureCommandKey("history-changed")); !errors.Is(err, protocol.ErrPreviewChanged) {
		t.Fatalf("confirmation crossed metadata change: %v", err)
	}
	if got, err := os.ReadFile(material); err != nil || string(got) != "workspace edit" {
		t.Fatalf("a refused rollback moved the working tree: %q, %v", got, err)
	}
	if history, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID}); err != nil || len(history.Data) != 3 {
		t.Fatalf("a refused rollback removed history: %+v, %v", history, err)
	}
	exclude := filepath.Join(workspace, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte("material.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	request = reviewRollback(t, endpoint, session.ID, runIDs[0], protocol.RollbackHistoryAndFiles)
	refusal := protocol.CommandOptions{IdempotencyKey: "file-rollback-checkpoint-conflict"}
	if _, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request, refusal); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("restore over ignored, unarchived material = %v, want workspace_changed", err)
	}
	if pending, err := stores.WorkspaceMutations.ListPending(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("definite checkout refusal left a pending intent: %+v, %v", pending, err)
	}
	if err := os.WriteFile(exclude, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request, refusal); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("the original refusal did not replay after its cause cleared: %v", err)
	}
	if got, err := os.ReadFile(material); err != nil || string(got) != "workspace edit" {
		t.Fatalf("a replayed checkout refusal moved the working tree: %q, %v", got, err)
	}
	request = reviewRollback(t, endpoint, session.ID, runIDs[0], protocol.RollbackHistoryAndFiles)
	execRuntimeSQL(t, home, `CREATE TRIGGER file_rollback_history_refusal BEFORE DELETE ON runs
		BEGIN SELECT RAISE(ABORT, 'test refused the rollback commit'); END`)
	failed := fixtureCommandKey("history-stays")
	for range 2 {
		if value, err := callSessionRollback(ctx, endpoint, request, failed); value != nil || !errors.Is(err, protocol.ErrInternal) {
			t.Fatalf("rollback whose history cannot be removed = %+v, %v", value, err)
		}
	}
	execRuntimeSQL(t, home, "DROP TRIGGER file_rollback_history_refusal")
	if got, err := os.ReadFile(material); err != nil || string(got) != checkpoint {
		t.Fatalf("file restore did not reach checkout before the history refusal: %q, %v", got, err)
	}
	if pending, err := stores.WorkspaceMutations.ListPending(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("failed rollback left a pending intent: %+v, %v", pending, err)
	}
	again := reviewRollback(t, endpoint, session.ID, runIDs[0], protocol.RollbackHistoryAndFiles)
	if _, err := callSessionRollback(ctx, endpoint, again, failed); !errors.Is(err, protocol.ErrKeyConflict) {
		t.Fatalf("the failed key admitted another preview: %v", err)
	}
	if history, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID}); err != nil || len(history.Data) != 3 {
		t.Fatalf("failed rollback lost its inputs: %+v, %v", history, err)
	}
	result, err := callSessionRollback(ctx, endpoint, again, fixtureCommandKey("rollback-after-the-failure"))
	if err != nil || result == nil || result.Draft == nil || result.Draft.RunID != runIDs[1] || len(result.Draft.Blocks) != 1 || result.Draft.Blocks[0].Text != "second turn" {
		t.Fatalf("a new rollback did not restore the first removed opening: %+v, %v", result, err)
	}
	if history, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID}); err != nil || len(history.Data) != 1 || history.Data[0].ID != runIDs[0] {
		t.Fatalf("retained history: %+v, %v", history, err)
	}
}

// A rollback whose end could not be stored holds its Session. The next start ends
// it, whatever the crash and the user left in the working tree.
func TestInterruptedFileRollbackEndsAtTheNextStart(t *testing.T) {
	const first, second = "first.txt", "second.txt"
	reviewed := map[string]string{first: "edited first", second: "edited second"}
	checkpoint := map[string]string{first: "first at the checkpoint", second: "second at the checkpoint"}
	for _, test := range []struct {
		name             string
		replaceDirectory bool
		found            map[string]string
		want             map[string]string
		state            protocol.MaintenanceState
		cause            error
	}{
		{name: "after_the_checkout", want: checkpoint, state: protocol.MaintenanceCommitted},
		{
			name: "after_directory_replacement", replaceDirectory: true, found: reviewed, want: reviewed,
			state: protocol.MaintenanceFailed, cause: protocol.ErrWorkspaceChanged,
		},
		{name: "within_the_checkout", found: map[string]string{second: reviewed[second]}, want: checkpoint, state: protocol.MaintenanceCommitted},
		{
			name: "after_new_work", found: map[string]string{second: "new work"},
			want:  map[string]string{first: checkpoint[first], second: "new work"},
			state: protocol.MaintenanceFailed, cause: protocol.ErrWorkspaceChanged,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			home, workspace := t.TempDir(), t.TempDir()
			t.Setenv("FLAME_HOME", home)
			if out, err := exec.CommandContext(t.Context(), "git", "-C", workspace, "init", "--quiet").CombinedOutput(); err != nil {
				t.Fatalf("initialize disposable workspace: %v: %s", err, out)
			}
			write := func(files map[string]string) {
				for name, content := range files {
					if err := os.WriteFile(filepath.Join(workspace, name), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			write(checkpoint)
			model, ctx := newReplyStub("ok"), t.Context()
			host, api, stores := openProtocolRuntime(t, model)
			session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
				WorkspaceID: testWorkspaceID(t, api, workspace), Title: "rollback recovery",
			}})
			if err != nil {
				t.Fatal(err)
			}
			started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "first turn"}}, nil)
			if err != nil {
				t.Fatal(err)
			}
			boundary := awaitBoundary(t, events, "first turn")
			waitForProtocolRunTerminal(t, ctx, api, started.RunID)
			write(reviewed)

			request := reviewRollback(t, host.Endpoint(), session.ID, started.RunID, protocol.RollbackHistoryAndFiles)
			other := reviewRollback(t, host.Endpoint(), session.ID, started.RunID, protocol.RollbackFiles)
			key := fixtureCommandKey("interrupted-file-rollback")
			execRuntimeSQL(t, home, `CREATE TRIGGER withhold_rollback_receipt BEFORE UPDATE OF payload ON idempotency_records
				BEGIN SELECT RAISE(ABORT, 'test withheld rollback receipt'); END`)
			if _, err := callSessionRollback(ctx, host.Endpoint(), request, key); !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
				t.Fatalf("file rollback without a stored end = %v", err)
			}
			execRuntimeSQL(t, home, "DROP TRIGGER withhold_rollback_receipt")
			next := protocol.StartRunRequest{Target: existingTarget(&boundary.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "second turn"}}}
			if _, err := host.Endpoint().Call[protocol.StartRunRequest, *protocol.Started](ctx, delivery.RunsStart, next, protocol.CommandOptions{IdempotencyKey: fixtureCommandKey("while-rollback-pending")}); !errors.Is(err, protocol.ErrSessionBusy) {
				t.Fatalf("run over an unfinished rollback = %v", err)
			}
			if _, err := callSessionRollback(ctx, host.Endpoint(), other, fixtureCommandKey("another-file-rollback")); !errors.Is(err, protocol.ErrSessionBusy) {
				t.Fatalf("second rollback over an unfinished one = %v", err)
			}
			held, err := api.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
			if err != nil || held.Current.Maintenance == nil || held.Current.Maintenance.State != protocol.MaintenanceRestoring {
				t.Fatalf("unfinished rollback is not visible: %+v, %v", held, err)
			}
			if err := host.Close(); err != nil {
				t.Fatal(err)
			}
			if err := stores.Close(); err != nil {
				t.Fatal(err)
			}
			var original string
			if test.replaceDirectory {
				original = filepath.Join(t.TempDir(), "original")
				if err := os.Rename(workspace, original); err != nil {
					t.Fatal(err)
				}
				if err := os.CopyFS(workspace, os.DirFS(original)); err != nil {
					t.Fatal(err)
				}
			}
			write(test.found)

			host, api, _ = openProtocolRuntime(t, model)
			for name, want := range test.want {
				if got, err := os.ReadFile(filepath.Join(workspace, name)); err != nil || string(got) != want {
					t.Fatalf("%s after the start = %q, %v, want %q", name, got, err, want)
				}
			}
			operation, err := host.Endpoint().Call[protocol.HistoryOperationRequest, *protocol.Maintenance](ctx, "history.operation",
				protocol.HistoryOperationRequest{SessionID: session.ID, OperationID: held.Current.Maintenance.ID}, protocol.CommandOptions{})
			if err != nil || operation.State != test.state {
				t.Fatalf("rollback after the start = %+v, %v, want %s", operation, err, test.state)
			}
			if _, err := callSessionRollback(ctx, host.Endpoint(), request, key); !errors.Is(err, test.cause) {
				t.Fatalf("receipt after the start = %v, want %v", err, test.cause)
			}
			if test.replaceDirectory {
				if err := os.Rename(workspace, filepath.Join(t.TempDir(), "replacement")); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(original, workspace); err != nil {
					t.Fatal(err)
				}
			}
			resumed, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "after recovery"}}, nil)
			if err != nil {
				t.Fatalf("the ended rollback still holds its session: %v", err)
			}
			awaitBoundary(t, events, "turn after recovery")
			waitForProtocolRunTerminal(t, ctx, api, resumed.RunID)
		})
	}
}

func TestUnfinishedFileRollbackKeepsHandoffOutOfTheWorkingTree(t *testing.T) {
	cfg := testRuntimeConfig(t)
	source, git := taskWorktreeTestRepository(t)
	cfg.defaultWorkspacePath = source
	cfg.checkpointDir = filepath.Join(cfg.stores.DataDirectory, "checkpoints")
	const name = "shared.txt"
	write := func(dir, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(source, "original")
	git("add", name)
	git("commit", "--quiet", "-m", "base")
	r := poMCPOpen(t, cfg)
	session := r.must(delivery.SessionsCreate, protocol.CreateSessionRequest{}, fixtureCommandKey("session")).(*protocol.SessionInfo)
	task := r.must(delivery.TaskWorktreesCreate, taskCreation(t, r, session.WorkspaceID, "HEAD", ""), fixtureCommandKey("task")).(*protocol.TaskTree)
	write(testWorkspace(t, r.api, task.WorkspaceID).Root.HostPath, "reviewed")
	preview := r.must(delivery.TaskWorktreesPreview, protocol.TaskKey{TaskID: task.ID, Version: task.Version}, "").(*protocol.Handoff)
	handoff := protocol.HandoffRequest{Preview: preview.Preview, Digest: preview.Digest}
	first := r.runText(session.ID, "initial files", fixtureCommandKey("first"))
	r.runText(session.ID, "later turn", fixtureCommandKey("second"))
	write(source, "reviewed")
	rollback := reviewRollback(t, r.Endpoint(), session.ID, first, protocol.RollbackFiles)
	key := fixtureCommandKey("rollback")
	execRuntimeSQL(t, cfg.stores.DataDirectory, `CREATE TRIGGER withhold_rollback_receipt BEFORE UPDATE OF payload ON idempotency_records
		BEGIN SELECT RAISE(ABORT, 'test withheld rollback receipt'); END`)
	_, err := callSessionRollback(t.Context(), r.Endpoint(), rollback, key)
	if !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("rollback without a receipt = %v", err)
	}
	execRuntimeSQL(t, cfg.stores.DataDirectory, "DROP TRIGGER withhold_rollback_receipt")
	firstApply := r.invoke(delivery.TaskWorktreesApply, handoff, fixtureCommandKey("during-rollback"))
	if !errors.Is(firstApply.Failure, protocol.ErrTaskNotReady) {
		t.Fatalf("handoff during rollback = %v", firstApply.Failure)
	}
	r.close()
	reopenTestStores(t, &cfg)
	execRuntimeSQL(t, cfg.stores.DataDirectory, `CREATE TRIGGER hold_recovery BEFORE DELETE ON pending_workspace_mutations
		BEGIN SELECT RAISE(ABORT, 'test withheld recovery'); END`)
	r = poMCPOpen(t, cfg)
	execRuntimeSQL(t, cfg.stores.DataDirectory, "DROP TRIGGER hold_recovery")
	apply := r.invoke(delivery.TaskWorktreesApply, handoff, fixtureCommandKey("after-restart"))
	before, err := os.ReadFile(filepath.Join(source, name))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := callSessionRollback(t.Context(), r.Endpoint(), rollback, key); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(apply.Failure, protocol.ErrTaskNotReady) || string(before) != "original" || git("status", "--porcelain") != "" {
		now, _ := os.ReadFile(filepath.Join(source, name))
		t.Fatalf("handoff during rollback: %v, file %q -> %q after replay, index %q", apply.Failure, before, now, git("show", ":"+name))
	}
	r.must(delivery.TaskWorktreesApply, handoff, fixtureCommandKey("after-rollback"))
	if got, err := os.ReadFile(filepath.Join(source, name)); err != nil || string(got) != "reviewed" || git("show", ":"+name) != "reviewed" {
		t.Fatalf("handoff after rollback = %q, %v", got, err)
	}
}

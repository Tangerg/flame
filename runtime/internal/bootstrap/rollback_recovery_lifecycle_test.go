package bootstrap

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

func TestFileRollbackRetriesTheOriginalIntent(t *testing.T) {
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
	if err := os.WriteFile(material, []byte("later edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := callSessionRollback(ctx, endpoint, request, fixtureCommandKey("workspace-changed")); !errors.Is(err, protocol.ErrWorkspaceChanged) {
		t.Fatalf("confirmation crossed workspace edit: %v", err)
	}
	if err := os.WriteFile(material, []byte("workspace edit"), 0600); err != nil {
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
	historyOnly := reviewRollback(t, endpoint, session.ID, runIDs[1], protocol.RollbackHistory)
	questionCrashDatabase(t, home, `CREATE TRIGGER file_rollback_history_refusal BEFORE DELETE ON runs
		BEGIN SELECT RAISE(ABORT, 'test refused the rollback commit'); END`)
	meta := protocol.CommandOptions{IdempotencyKey: "original-file-rollback"}
	if value, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request, meta); value != nil || !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("refused history commit = %+v, %v, want a retained original outcome", value, err)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER file_rollback_history_refusal")
	if got, err := os.ReadFile(material); err != nil || string(got) != checkpoint {
		t.Fatalf("file restore did not reach checkout before the history refusal: %q, %v", got, err)
	}
	if _, err := callSessionRollback(ctx, endpoint, historyOnly, "history-would-displace-files-rollback"); !errors.Is(err, protocol.ErrSessionBusy) {
		t.Fatalf("history-only rollback could displace the original draft: %v", err)
	}
	if _, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request,
		protocol.CommandOptions{IdempotencyKey: "different-file-rollback"}); !errors.Is(err, protocol.ErrSessionBusy) {
		t.Fatalf("another key could adopt the original rollback: %v", err)
	}
	changed := request
	changed.Preview = historyOnly.Preview
	if _, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, changed, meta); !errors.Is(err, protocol.ErrKeyConflict) {
		t.Fatalf("original key admitted changed restore scope: %v", err)
	}
	if history, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID}); err != nil || len(history.Data) != 3 {
		t.Fatalf("unfinished rollback lost its inputs: %+v, %v", history, err)
	}
	result, err := endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request, meta)
	if err != nil || result == nil || result.Draft == nil || result.Draft.RunID != runIDs[1] || len(result.Draft.Blocks) != 1 || result.Draft.Blocks[0].Text != "second turn" {
		t.Fatalf("retry did not restore the first removed opening: %+v, %v", result, err)
	}
	if history, err := api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID}); err != nil || len(history.Data) != 1 || history.Data[0].ID != runIDs[0] {
		t.Fatalf("retained history: %+v, %v", history, err)
	}
	if pending, err := stores.WorkspaceMutations.ListPending(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("completed rollback left a pending intent: %+v, %v", pending, err)
	}
}

func TestUnfinishedFileRollbackFencesTheSessionUntilRecovery(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed; file rollback recovery needs the checkpoint store")
	}
	home := t.TempDir()
	t.Setenv("FLAME_HOME", home)
	workspace := t.TempDir()
	if out, err := exec.Command("git", "-C", workspace, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init workspace: %v: %s", err, out)
	}
	material := filepath.Join(workspace, "material.txt")
	if err := os.WriteFile(material, []byte("checkpoint material"), 0o644); err != nil {
		t.Fatal(err)
	}
	model := newReplyStub("ok")
	ctx := t.Context()

	first, api, stores := openProtocolRuntime(t, model)
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, workspace), Title: "rollback recovery",
	}})
	if err != nil {
		t.Fatalf("sessions.create: %v", err)
	}
	started, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "first turn"}}, nil)
	if err != nil {
		t.Fatalf("runs.start: %v", err)
	}
	boundary := awaitBoundary(t, events, "first turn")
	next := protocol.StartRunRequest{Target: existingTarget(&boundary.Info), Input: []protocol.InputBlock{{Kind: protocol.InputText, Text: "second turn"}}}
	waitForProtocolRunTerminal(t, ctx, api, started.RunID)
	if err := os.WriteFile(material, []byte("material after the checkpoint"), 0o644); err != nil {
		t.Fatal(err)
	}

	original := reviewRollback(t, first.Endpoint(), session.ID, started.RunID, protocol.RollbackHistoryAndFiles)
	filesOnly := reviewRollback(t, first.Endpoint(), session.ID, started.RunID, protocol.RollbackFiles)
	const originalKey = "recover-unfinished-file-rollback"
	questionCrashDatabase(t, home, `CREATE TRIGGER block_rollback_receipt BEFORE UPDATE OF payload ON idempotency_records
		BEGIN SELECT RAISE(ABORT, 'test withheld rollback receipt'); END`)
	if _, err := callSessionRollback(ctx, first.Endpoint(), original, originalKey); !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("file rollback with a refused receipt = %v, want an unfinished operation", err)
	}
	questionCrashDatabase(t, home, "DROP TRIGGER block_rollback_receipt")
	pending, err := stores.WorkspaceMutations.ListPending(ctx)
	if err != nil || len(pending) != 1 || pending[0].Receipt.Key != originalKey {
		t.Fatalf("original rollback did not retain its receipt identity: %+v, %v", pending, err)
	}
	unfinished := pending[0]

	if _, err := first.Endpoint().Call[protocol.StartRunRequest, *protocol.Started](ctx, delivery.RunsStart, next, protocol.CommandOptions{IdempotencyKey: "while-rollback-pending"}); !errors.Is(err, protocol.ErrSessionBusy) {
		t.Fatalf("runs.start over an unrecovered tree = %v, want maintenance_pending", err)
	}
	if _, err := callSessionRollback(ctx, first.Endpoint(), filesOnly, fixtureCommandKey("another-file-rollback")); !errors.Is(err, protocol.ErrSessionBusy) {
		t.Fatalf("a second rollback over an unrecovered tree = %v, want session_busy", err)
	}
	if pending, err := stores.WorkspaceMutations.ListPending(ctx); err != nil ||
		len(pending) != 1 || pending[0] != unfinished {
		t.Fatalf("pending = (%+v, %v), want the unfinished operation intact", pending, err)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("close Runtime: %v", err)
	}
	const later = "new work after the checkout"
	if err := os.WriteFile(material, []byte(later), 0600); err != nil {
		t.Fatal(err)
	}
	uncertain, observer, _ := openProtocolRuntime(t, model)
	observed, err := observer.query[*protocol.SessionInfo](ctx, "sessions.get", protocol.GetSessionRequest{SessionID: session.ID})
	if err != nil || observed.Current.Maintenance == nil || observed.Current.Maintenance.State != protocol.MaintenanceNeedsReconciliation {
		t.Fatalf("unconfirmed checkout is not visible: %+v, %v", observed, err)
	}
	m, err := uncertain.Endpoint().Call[protocol.HistoryOperationRequest, *protocol.Maintenance](ctx, "history.operation", protocol.HistoryOperationRequest{SessionID: session.ID, OperationID: observed.Current.Maintenance.ID}, protocol.CommandOptions{})
	if err != nil || m.State != protocol.MaintenanceNeedsReconciliation || len(m.Effects) != 1 || m.Effects[0].State != protocol.EffectUnknown {
		t.Fatalf("uncertain maintenance: %+v, %v", m, err)
	}
	if _, err := callSessionRollback(ctx, uncertain.Endpoint(), original, originalKey); !errors.Is(err, protocol.ErrDispatchUnconfirmed) {
		t.Fatalf("retry crossed a different working tree: %v", err)
	}
	if got, err := os.ReadFile(material); err != nil || string(got) != later {
		t.Fatalf("recovery destroyed subsequent edits: %q %v", got, err)
	}
	if err := uncertain.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(material, []byte("checkpoint material"), 0600); err != nil {
		t.Fatal(err)
	}
	restarted, api, stores := openProtocolRuntime(t, model)
	if pending, err := stores.WorkspaceMutations.ListPending(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("pending after recovery = (%+v, %v), want none", pending, err)
	}
	if content, err := os.ReadFile(material); err != nil || string(content) != "checkpoint material" {
		t.Fatalf("material after recovery = %q, error = %v", content, err)
	}
	if receipt, err := callSessionRollback(ctx, restarted.Endpoint(), original, originalKey); err != nil || receipt == nil || receipt.Maintenance.State != protocol.MaintenanceCommitted || receipt.Maintenance.SessionID != session.ID {
		t.Fatalf("original rollback receipt after restart = %+v, %v", receipt, err)
	}
	resumedRun, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "after recovery"}}, nil)
	if err != nil {
		t.Fatalf("runs.start after recovery: %v", err)
	}
	awaitBoundary(t, events, "turn after recovery")
	waitForProtocolRunTerminal(t, ctx, api, resumedRun.RunID)
}

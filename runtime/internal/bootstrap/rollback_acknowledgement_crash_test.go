package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/protocol"

	modernsqlite "modernc.org/sqlite"
)

const (
	rollbackCrashMethod   = delivery.Name("history.rollback")
	rollbackCrashKey      = "rollback-acknowledgement-crash"
	rollbackCrashProvider = "openai"
	rollbackReceiptWrite  = "receipt write"
	rollbackReceiptCommit = "receipt commit"
)

func callSessionRollback(ctx context.Context, endpoint *delivery.Endpoint, request protocol.Confirmation, key string) (*protocol.RollbackResult, error) {
	return endpoint.Call[protocol.Confirmation, *protocol.RollbackResult](
		ctx, rollbackCrashMethod, request, protocol.CommandOptions{IdempotencyKey: key},
	)
}

func TestRollbackAcknowledgementCrashHelper(t *testing.T) {
	cut := os.Getenv("FLAME_TEST_ROLLBACK_CRASH_CUT")
	if cut == "" {
		return
	}
	if cut == rollbackReceiptWrite {
		if err := modernsqlite.RegisterScalarFunction("test_crash_rollback_ack", 0, func(_ *modernsqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
			os.Exit(commandCrashExit)
			return nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	home := os.Getenv("FLAME_HOME")
	restoreType := protocol.RollbackScope(os.Getenv("FLAME_TEST_ROLLBACK_CRASH_SCOPE"))
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	defer stores.Close()
	cfg := protocolRuntimeConfig(t, stores, newReplyStub("unused"))
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(rollbackCrashProvider, completedResponsesModel)
	host, api := buildProtocolRuntime(t, cfg, home)
	endpoint := host.Endpoint()
	switch cut {
	case rollbackReceiptWrite:
		questionCrashDatabase(t, home, `CREATE TRIGGER rollback_ack_crash BEFORE UPDATE OF payload ON idempotency_records BEGIN SELECT test_crash_rollback_ack(); END`)
	case rollbackReceiptCommit:
		if restoreType == protocol.RollbackHistory {
			endpoint, err = delivery.NewEndpoint(api.handler, delivery.EndpointConfig{
				Lifetime:         t.Context(),
				IdempotencyStore: atomicReceiptCommitCrashStore{ReplayStore: stores.Idempotency},
				ValidateStorage:  stores.ValidateDirectory,
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	default:
		t.Fatalf("unknown rollback crash cut %q", cut)
	}
	meta := protocol.CommandOptions{IdempotencyKey: rollbackCrashKey}
	var request protocol.Confirmation
	if err := json.Unmarshal([]byte(os.Getenv("FLAME_TEST_ROLLBACK_REQUEST")), &request); err != nil {
		t.Fatal(err)
	}
	result := endpoint.Invoke(t.Context(), rollbackCrashMethod, request, meta)
	if cut == rollbackReceiptCommit && restoreType != protocol.RollbackHistory && result.Failure == nil {
		if response, ok := result.Value.(*protocol.RollbackResult); ok && response.Maintenance.State == protocol.MaintenanceCommitted {
			os.Exit(commandCrashExit)
		}
	}
	t.Fatalf("rollback acknowledgement crash not reached: %+v", result.Failure)
}

func TestRollbackAcknowledgementSurvivesProcessCrash(t *testing.T) {
	for _, scope := range []protocol.RollbackScope{protocol.RollbackHistory, protocol.RollbackFiles, protocol.RollbackHistoryAndFiles} {
		t.Run(string(scope), func(t *testing.T) {
			for _, cut := range []string{rollbackReceiptWrite, rollbackReceiptCommit} {
				t.Run(cut, func(t *testing.T) { testRollbackAcknowledgementCrash(t, cut, scope) })
			}
		})
	}
}

func testRollbackAcknowledgementCrash(t *testing.T, cut string, scope protocol.RollbackScope) {
	t.Helper()
	const discardedInput = "Original draft to return after rollback"
	const originalFile = "Retained checkpoint\n"
	const laterFile = "Later working-tree edit\n"
	const newFile = "Edit after the rollback committed\n"
	upstream := httptest.NewServer(http.HandlerFunc(serveCompletedResponses))
	t.Cleanup(upstream.Close)
	cfg := testRuntimeConfig(t)
	cfg.maintenance = noMaintenance{}
	var material string
	if scope != protocol.RollbackHistory {
		material = prepareRollbackWorkspace(t, &cfg, originalFile)
	}
	cfg.modelProviders = nil
	cfg.defaultSelection = testsupport.MustModelSelection(rollbackCrashProvider, completedResponsesModel)
	runtime := poMCPOpen(t, cfg)
	provider := activateModelProviders(runtime)
	runtime.must(delivery.ProvidersUpdate, protocol.UpdateProviderRequest{Version: providerConfig(runtime, rollbackCrashProvider).Version,
		Provider:   rollbackCrashProvider,
		Credential: &protocol.SecretEdit{Op: protocol.SecretSet, Value: new("test-key")},
		BaseURL:    protocol.Set(upstream.URL),
	}, "configure-rollback-provider")
	ctx := t.Context()
	session, err := runtime.api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{Title: "Rollback receipt"}})
	if err != nil {
		t.Fatal(err)
	}
	var runIDs []string
	for index, input := range []string{"First turn to retain", discardedInput} {
		if material != "" && index == 1 {
			if err := os.WriteFile(material, []byte(laterFile), 0600); err != nil {
				t.Fatal(err)
			}
		}
		started, events, err := runtime.api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: input}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitBoundary(t, events, "original turn to complete")
		waitForProtocolRunTerminal(t, ctx, runtime.api, started.RunID)
		runIDs = append(runIDs, started.RunID)
	}
	runtime.must(delivery.PluginsSetEnablement, runtime.enablement(provider.ID, false), "retire-fixture-provider")
	request := reviewRollback(t, runtime.Endpoint(), session.ID, runIDs[0], scope)
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	home := cfg.stores.DataDirectory
	runtime.close()
	if err := cfg.stores.Close(); err != nil {
		t.Fatal(err)
	}
	requireCrash(t, "TestRollbackAcknowledgementCrashHelper", "FLAME_HOME="+home, "FLAME_TEST_ROLLBACK_CRASH_CUT="+cut,
		"FLAME_TEST_ROLLBACK_REQUEST="+string(encoded), "FLAME_TEST_ROLLBACK_CRASH_SCOPE="+string(scope))
	wantRuns := runsAfterRollbackCut(cut, scope)
	if cut == rollbackReceiptWrite {
		questionCrashDatabase(t, home, "DROP TRIGGER rollback_ack_crash")
	}
	if material != "" {
		got, err := os.ReadFile(material)
		if err != nil || string(got) != originalFile {
			t.Fatalf("working tree after receipt cut = %q, %v, want %q", got, err, originalFile)
		}
		if cut == rollbackReceiptCommit {
			if err := os.WriteFile(material, []byte(newFile), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	reopenTestStores(t, &cfg)
	if material != "" && cut == rollbackReceiptWrite {
		persisted, err := cfg.stores.Runs.ListRuns(ctx, testsupport.MustSessionID(session.ID))
		if err != nil || len(persisted) != 2 {
			t.Fatalf("history changed before the receipt committed: %v, %v", persisted, err)
		}
		pending, err := cfg.stores.WorkspaceMutations.ListPending(ctx)
		if err != nil || len(pending) != 1 || pending[0].ToRunID.String() != runIDs[0] || pending[0].Receipt.Key != rollbackCrashKey {
			t.Fatalf("crash lost the original workspace intent: %+v, %v", pending, err)
		}
	}
	restarted := poMCPOpen(t, cfg)
	beforeReplay, err := restarted.api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(beforeReplay.Data) != wantRuns {
		t.Fatalf("history after %s = %+v, %v, want %d Runs", cut, beforeReplay, err, wantRuns)
	}
	meta := protocol.CommandOptions{IdempotencyKey: rollbackCrashKey}
	wantDropped := 1
	if scope == protocol.RollbackFiles {
		wantDropped = 0
	}
	if material != "" {
		if pending, err := cfg.stores.WorkspaceMutations.ListPending(ctx); err != nil || len(pending) != 0 {
			t.Fatalf("startup left the completed intent pending: %+v, %v", pending, err)
		}
		if cut == rollbackReceiptWrite {
			if err := os.WriteFile(material, []byte(newFile), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	var firstID string
	for range 2 {
		receipt, err := restarted.Endpoint().Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, request, meta)
		if err != nil {
			t.Fatalf("rollback could not recover its original receipt: %v", err)
		}
		checkRollbackReceipt(t, receipt, session.ID, wantDropped, runIDs[1], discardedInput)
		if receipt.Draft != nil {
			if firstID != "" && firstID != receipt.Draft.ID {
				t.Fatal("replay created a second editor draft")
			}
			firstID = receipt.Draft.ID
		}
		operation, err := restarted.Endpoint().Call[protocol.HistoryOperationRequest, *protocol.Maintenance](ctx, "history.operation", protocol.HistoryOperationRequest{SessionID: session.ID, OperationID: receipt.Maintenance.ID}, protocol.CommandOptions{})
		if err != nil || operation.State != protocol.MaintenanceCommitted || operation.HistoryID != receipt.Maintenance.HistoryID {
			t.Fatalf("public rollback operation: %+v, %v", operation, err)
		}
	}
	changed := request
	changed.Preview.ID = "another-preview"
	if response, err := restarted.Endpoint().Call[protocol.Confirmation, *protocol.RollbackResult](ctx, rollbackCrashMethod, changed, meta); response != nil || !errors.Is(err, protocol.ErrKeyConflict) {
		t.Fatalf("changed rollback reused the committed key: %+v, %v", response, err)
	}
	remaining, err := restarted.api.query[*protocol.Page[protocol.Run]](ctx, "runs.list", protocol.ListRunsRequest{SessionID: session.ID})
	if err != nil || len(remaining.Data) != 2-wantDropped || remaining.Data[len(remaining.Data)-1].ID != runIDs[0] {
		t.Fatalf("replayed rollback changed the retained timeline: %+v, %v", remaining, err)
	}
	if material != "" {
		if got, err := os.ReadFile(material); err != nil || string(got) != newFile {
			t.Fatalf("a receipt replay performed another checkout: %q, %v", got, err)
		}
	}
}

// prepareRollbackWorkspace gives a file-restoring rollback a git workspace with
// checkpoints and returns the file the scenario edits.
func prepareRollbackWorkspace(t *testing.T, cfg *assemblyConfig, original string) string {
	t.Helper()
	cfg.maintenance = nil
	cfg.checkpointDir = filepath.Join(cfg.stores.DataDirectory, "checkpoints")
	if output, err := exec.CommandContext(t.Context(), "git", "-C", cfg.defaultWorkspacePath, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("initialize disposable workspace: %v\n%s", err, output)
	}
	material := filepath.Join(cfg.defaultWorkspacePath, "material.txt")
	if err := os.WriteFile(material, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	return material
}

// runsAfterRollbackCut is the number of Runs the restarted Runtime must list
// before the original rollback is replayed.
func runsAfterRollbackCut(cut string, scope protocol.RollbackScope) int {
	if scope == protocol.RollbackFiles || cut == rollbackReceiptWrite && scope == protocol.RollbackHistory {
		return 2
	}
	return 1
}

// checkRollbackReceipt requires the replayed receipt to name the original
// session and, when a Run was dropped, the dropped Run with its exact input.
func checkRollbackReceipt(t *testing.T, receipt *protocol.RollbackResult, sessionID string, wantDropped int, droppedRunID, droppedInput string) {
	t.Helper()
	if receipt == nil || receipt.Maintenance.State != protocol.MaintenanceCommitted || receipt.Maintenance.SessionID != sessionID {
		t.Fatalf("rollback could not recover its original receipt: %+v", receipt)
	}
	if wantDropped == 0 {
		if receipt.Draft != nil || receipt.Maintenance.HistoryID != "" {
			t.Fatalf("files-only rollback changed history: %+v", receipt)
		}
		return
	}
	draft := receipt.Draft
	if receipt.Maintenance.HistoryID == "" || draft == nil || draft.RunID != droppedRunID || len(draft.Blocks) != 1 || draft.Blocks[0].Text != droppedInput {
		t.Fatalf("rollback receipt changed the dropped original input: %+v", draft)
	}
}

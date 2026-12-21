package bootstrap

import (
	"context"
	"database/sql/driver"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tangerg/flame/packages/local-runtime/disttest"
	"github.com/Tangerg/flame/runtime/internal/adapter/persistence"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/agent/sessions"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	rundomain "github.com/Tangerg/flame/runtime/internal/domain/run"
	"github.com/Tangerg/flame/runtime/internal/testsupport"
	"github.com/Tangerg/flame/runtime/internal/testsupport/persistencefixture"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/plugin/runmaintenance"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/Tangerg/flame/sdk/go/runoutcome"

	scoperun "github.com/Tangerg/scope/agent/run"
	"github.com/Tangerg/scope/core/chat"
	modernsqlite "modernc.org/sqlite"
)

const (
	rootCompletionCrashPath = "FLAME_TEST_ROOT_COMPLETION_CRASH_PATH"
	rootCompletionCrashCut  = "FLAME_TEST_ROOT_COMPLETION_CRASH_CUT"
	rootCompletionTrace     = "FLAME_TEST_ROOT_COMPLETION_TRACE"
	rootCompletionTx        = "transaction"
	rootCompletionMaintain  = "maintenance"
	rootCompletionCancel    = "cancellation-reserved"
	rootCompletionLateClaim = "cancellation-late-reservation"
	rootCompletionReply     = "Original completed reply."
)

type crashAtRootMaintenance struct{}

func (crashAtRootMaintenance) Maintain(context.Context, identity.RunID) []error {
	os.Exit(commandCrashExit)
	return nil
}

type crashAfterLateCancellationClaim struct {
	operation.ReplayStore
	entered chan<- struct{}
	proceed <-chan struct{}
}

func (g crashAfterLateCancellationClaim) Claim(ctx context.Context, claim operation.ReplayClaim, owner operation.SettlementOwner) (operation.ReplayRecord, bool, error) {
	if claim.Key != activeRootCancelKey {
		return g.ReplayStore.Claim(ctx, claim, owner)
	}
	close(g.entered)
	<-g.proceed
	record, claimed, err := g.ReplayStore.Claim(ctx, claim, owner)
	if err == nil && !claimed && errors.Is(record.Refusal, runs.ErrRunFinished) {
		os.Exit(commandCrashExit)
	}
	return record, claimed, err
}

func rootCompletionConfig(t *testing.T, stores *persistence.Bundle, model chat.Model, cut string) assemblyConfig {
	t.Helper()
	if cut == rootCompletionMaintain {
		runner := testsupport.NewProcessRunner(t, testsupport.CurrentDistribution(t), filepath.Join(stores.DataDirectory, "runner"))
		return protocolRuntimeConfigWithRunner(t, stores, model, runner)
	}
	return protocolRuntimeConfig(t, stores, model)
}

func TestScopeRootCompletionCrashHelper(t *testing.T) {
	path := os.Getenv(rootCompletionCrashPath)
	if path == "" {
		return
	}
	cut := os.Getenv(rootCompletionCrashCut)
	if cut == rootCompletionTx {
		err := modernsqlite.RegisterScalarFunction("test_exit_during_root_completion", 1, exitDuringRootCompletion)
		if err != nil {
			t.Fatal(err)
		}
	}

	home := os.Getenv("FLAME_HOME")
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	reply := newReplyStub(rootCompletionReply)
	model := delegateRestartModel{chat.ModelFunc(releasedReply{release: release, reply: reply}.Call)}
	cfg := rootCompletionConfig(t, stores, model, cut)
	if cut == rootCompletionMaintain || cut == rootCompletionCancel {
		cfg.maintenance = crashAtRootMaintenance{}
	}
	host := assembleTestRuntime(t, cfg)
	defer host.Close()
	api, err := protocolHandler(host, home)
	if err != nil {
		t.Fatal(err)
	}
	var replayStore operation.ReplayStore = stores.Idempotency
	reserved, submit := make(chan struct{}), make(chan struct{})
	releaseSubmit := sync.OnceFunc(func() { close(submit) })
	defer releaseSubmit()
	switch cut {
	case rootCompletionCancel:
		replayStore = cancellationReservationGate{stores.Idempotency, activeRootCancelKey, reserved, submit}
	case rootCompletionLateClaim:
		replayStore = crashAfterLateCancellationClaim{stores.Idempotency, reserved, submit}
	}
	if err := startTestRuntimeWithReplayStore(t, host, api, stores, replayStore); err != nil {
		t.Fatal(err)
	}
	if trace := os.Getenv(rootCompletionTrace); cut == rootCompletionMaintain && trace != "" {
		contract, err := runmaintenance.Contract()
		if err != nil {
			t.Fatal(err)
		}
		runtime := &poMCPRuntime{t: t, Instance: host, api: api}
		installCallContributor(t, runtime, fixturePath("call-contributor"), "completed-run", trace, contract)
	}
	if cut == rootCompletionTx {
		questionCrashDatabase(t, home, `CREATE TRIGGER crash_root_completion BEFORE UPDATE OF outcome ON runs
			WHEN NEW.outcome = 'completed'
			BEGIN SELECT test_exit_during_root_completion(
				(`+testSessionScopeBatches+`)
			); END`)
	}
	ctx := t.Context()
	session, err := api.command[*protocol.SessionInfo](ctx, "sessions.create", protocol.CreateSessionRequest{SessionDestination: protocol.SessionDestination{
		WorkspaceID: testWorkspaceID(t, api, home), Title: "root completion crash",
	}})
	if err != nil {
		t.Fatal(err)
	}
	opened, events, err := api.startObserved(ctx, session.ID, []protocol.InputBlock{{Kind: protocol.InputText, Text: "Complete this Run."}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(opened)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	cancelReply := make(chan protocol.OperationResult, 1)
	if cut == rootCompletionCancel || cut == rootCompletionLateClaim {
		request := saveCancelRequest(t, path, cancelRequest(t, api, opened.RunID, activeRootCancelReason))
		go func() {
			cancelReply <- host.Endpoint().Invoke(ctx, delivery.RunsCancel, request, protocol.CommandOptions{IdempotencyKey: activeRootCancelKey})
		}()
		waitForSignal(t, reserved, "the original cancellation reservation cut")
	}
	close(release)
	awaitBoundary(t, events, "model invocation")
	if cut == rootCompletionLateClaim {
		releaseSubmit()
		select {
		case reply := <-cancelReply:
			t.Fatalf("the late cancellation did not reach its commit cut: %+v", reply)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	t.Fatal("the Run never reached the completion crash cut")
}

func TestScopeRootCompletionIsAtomicAfterProcessExit(t *testing.T) {
	type maintenanceEvent struct {
		ID  string                      `json:"id"`
		Run runmaintenance.CompletedRun `json:"run"`
	}
	for _, cut := range []string{rootCompletionTx, rootCompletionMaintain, rootCompletionCancel, rootCompletionLateClaim} {
		t.Run(cut, func(t *testing.T) {
			home := disttest.TempDirectory(t)
			t.Setenv("FLAME_HOME", home)
			maintenance := make(chan maintenanceEvent, 1)
			var maintenanceCalls atomic.Int32
			if cut == rootCompletionMaintain {
				testsupport.StartRecoveryRunner(t, testsupport.CurrentDistribution(t), filepath.Join(home, "runner"))
				sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
					var event maintenanceEvent
					if err := json.UnmarshalRead(request.Body, &event); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if maintenanceCalls.Add(1) == 1 {
						maintenance <- event
					} else {
						t.Error("maintenance dispatched more than once")
					}
					w.WriteHeader(http.StatusNoContent)
				}))
				t.Cleanup(sink.Close)
				t.Setenv(rootCompletionTrace, sink.URL)
			}
			path := filepath.Join(t.TempDir(), "original-run.json")
			requireCrash(t, "TestScopeRootCompletionCrashHelper", rootCompletionCrashPath+"="+path, rootCompletionCrashCut+"="+cut)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var original protocol.Started
			if err := json.Unmarshal(raw, &original); err != nil {
				t.Fatal(err)
			}
			want := runoutcome.Completed
			if cut == rootCompletionTx {
				questionCrashDatabase(t, home, "DROP TRIGGER crash_root_completion")
				want = runoutcome.Lost
			}
			originalCall := assertRootCompletionAtCrash(t, home, original, cut)
			var dispatched atomic.Int32
			model := delegateRestartModel{chat.ModelFunc(func(context.Context, *chat.Request) (*chat.Response, error) {
				dispatched.Add(1)
				return nil, errors.New("recovery must not dispatch a new model call")
			})}
			stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
			if err != nil {
				t.Fatal(err)
			}
			cfg := rootCompletionConfig(t, stores, model, cut)
			host, api := buildProtocolRuntime(t, cfg, home)
			ctx := t.Context()
			run, err := api.query[*protocol.RunDetail](ctx, "runs.get", getRunRequest(t, api, original.RunID))
			if err != nil {
				t.Fatal(err)
			}
			if run.Run.Status != protocol.RunStatusFinished || run.Run.Outcome == nil || run.Run.Outcome.Kind != want {
				t.Errorf("recovered original Run: status = %s, outcome = %+v, want %s", run.Run.Status, run.Run.Outcome, want)
			}
			calls, err := api.query[*protocol.Page[protocol.Invocation]](ctx, "invocations.list", protocol.ListInvocationsRequest{SessionKey: original.SessionKey, RunID: original.RunID})
			if err != nil || len(calls.Data) != 1 || calls.Data[0].ID != originalCall.CallID ||
				calls.Data[0].SessionKey != original.SessionKey || calls.Data[0].RunID != original.RunID || calls.Data[0].State != protocol.ModelInvocationCompleted ||
				!calls.Data[0].StartedAt.Equal(originalCall.StartedAt) || !calls.Data[0].EndedAt.Equal(originalCall.FinishedAt) {
				t.Fatalf("recovery changed the original completed model call: %+v, %v", calls, err)
			}
			items, err := api.query[*protocol.Page[protocol.Item]](ctx, "items.list", protocol.ListItemsRequest{SessionKey: original.SessionKey, RunID: original.RunID, Order: protocol.ItemOrderAsc})
			if err != nil {
				t.Fatal(err)
			}
			var answers int
			for _, item := range items.Data {
				if item.Kind != protocol.ItemAssistant {
					continue
				}
				answers++
				if item.State != protocol.ItemSettled || len(item.Body.Blocks) != 1 || item.Body.Blocks[0].Text != rootCompletionReply {
					t.Errorf("original assistant output changed: %+v", item)
				}
			}
			if answers != 1 || dispatched.Load() != 0 {
				t.Fatalf("recovery left %d assistant answers and dispatched %d model calls", answers, dispatched.Load())
			}
			if cut == rootCompletionMaintain {
				if maintenanceCalls.Load() != 0 {
					t.Fatal("maintenance was dispatched before the original Runtime exited")
				}
				resumed := make(chan struct{})
				resume := host.application.workers.resumeMaintenance
				host.application.workers.resumeMaintenance = func(ctx context.Context) {
					resume(ctx)
					close(resumed)
				}
				host.startWorkers()
				select {
				case event := <-maintenance:
					if event.Run.RunID != original.RunID || event.Run.SessionID != run.Run.SessionID {
						t.Fatalf("recovered maintenance changed the original target: %+v", event.Run)
					}
					waitForSignal(t, resumed, "the maintenance recovery pass to finish")
					assertMaintenanceObserved(t, stores, event.ID, testsupport.MustRunID(original.RunID))
				case <-time.After(lifecycleWaitBudget(t)):
					t.Fatal("restart did not dispatch the captured maintainer")
				}
			}
			if cut == rootCompletionCancel || cut == rootCompletionLateClaim {
				history := readWaitingChildScopeLog(t, home)
				if controls := waitingChildHostControls(history, history.Root.String()); controls != 0 {
					t.Fatalf("the natural completion received %d cancellation controls", controls)
				}
				if _, err := api.command[*protocol.Removed](ctx, "sessions.delete", deletionRequest(t, api, run.Run.SessionID)); err != nil {
					t.Fatal(err)
				}
				request := loadCancelRequest(t, path)
				result := host.Endpoint().Invoke(ctx, delivery.RunsCancel, request, protocol.CommandOptions{IdempotencyKey: activeRootCancelKey})
				if !errors.Is(result.Failure, protocol.ErrRunNotCancellable) {
					t.Fatalf("the root completion lost the original cancellation refusal: %+v", result)
				}
			}
		})
	}
}

func assertMaintenanceObserved(t *testing.T, stores *persistence.Bundle, commandID string, runID identity.RunID) {
	t.Helper()
	_, pending, err := stores.Runs.PendingMaintenance(t.Context(), runID)
	if err != nil || pending {
		t.Fatalf("recovered maintenance pending = %t, %v", pending, err)
	}
	command, found, err := stores.PluginCommands.Get(t.Context(), commandID)
	if err != nil || !found || command.Snapshot().Phase != plugin.CommandSucceeded {
		t.Fatalf("original maintenance command was not observed: %v, %v, %v", command, found, err)
	}
}

func assertRootCompletionAtCrash(t *testing.T, home string, original protocol.Started, cut string) runs.ModelInvocationCommit {
	t.Helper()
	committed := cut != rootCompletionTx
	if got := scopeRootCompleted(readWaitingChildScopeLog(t, home)); got != committed {
		t.Errorf("original Scope completion committed = %t at %s, want %t", got, cut, committed)
	}
	stores, err := persistence.Open(t.Context(), persistence.Config{DataDirectory: home, ValidateDirectory: persistencefixture.UnleasedDirectory})
	if err != nil {
		t.Fatal(err)
	}
	defer stores.Close()
	run, found, err := stores.Runs.Run(t.Context(), testsupport.MustRunID(original.RunID))
	if err != nil || !found {
		t.Fatalf("read original Run at %s: found = %t, %v", cut, found, err)
	}
	ending, _ := run.Ending()
	_, completed := ending.(rundomain.Completed)
	if completed != committed || run.State().IsTerminal() != committed {
		t.Errorf("original Run at %s: state = %s, ending = %+v, Scope completion should be committed = %t", cut, run.State(), ending, committed)
	}
	calls, err := stores.ModelInvocations.PageModelInvocations(t.Context(), testsupport.MustRunID(original.RunID), sessions.InvocationPosition{}, sessions.InvocationPosition{}, 2)
	if err != nil || len(calls) != 1 || calls[0].State != modelref.InvocationCompleted {
		t.Fatalf("original completed model call at %s: %+v, %v", cut, calls, err)
	}
	return calls[0]
}

func scopeRootCompleted(log scoperun.Log) bool {
	for _, entry := range log.Entries {
		if exit, ok := entry.Record.(scoperun.Exited); ok && exit.Process == log.Root &&
			exit.Termination.Cause() == scoperun.TerminationCauseCompletion {
			return true
		}
	}
	return false
}

// exitDuringRootCompletion exits the process inside the Run transaction once
// it can see the original Scope completion in the same commit.
func exitDuringRootCompletion(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
	payload, ok := args[0].([]byte)
	if !ok {
		return nil, errors.New("the Run transaction had no Scope head")
	}
	log, err := waitingChildScopeLog(payload)
	if err != nil || !scopeRootCompleted(log) {
		return nil, errors.Join(err, errors.New("the Run transaction did not see the original Scope completion"))
	}
	os.Exit(commandCrashExit)
	return nil, nil
}

// releasedReply answers with its stub only after the test releases the call.
type releasedReply struct {
	release <-chan struct{}
	reply   *replyStub
}

func (r releasedReply) Call(ctx context.Context, request *chat.Request) (*chat.Response, error) {
	select {
	case <-r.release:
		return r.reply.Call(ctx, request)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
